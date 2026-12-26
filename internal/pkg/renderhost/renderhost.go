// Package renderhost models the per-artefact origin layout used to isolate artefacts:
// every artefact is served from its own origin <artefact-uuid>.<artefact domain>, and the
// artefact domain MUST be a different site (registrable domain) than the app.
//
// Giving each artefact a real, unique origin lets it use localStorage / IndexedDB while the
// browser's same-origin policy confines any script it runs (including XSS) to that origin.
// Keeping the artefact domain on a separate site guarantees app cookies are never sent to
// artefacts, artefacts cannot set cookies for the app, and app requests coming from an
// artefact are always Sec-Fetch-Site: cross-site.
package renderhost

import (
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/publicsuffix"
)

var (
	labelRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	// canonical lowercase UUID, as produced by uuid.UUID.String().
	artefactLabelRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

// Host is the parsed artefact domain configuration (scheme, domain, optional port).
type Host struct {
	scheme string
	domain string
	port   string
}

// Parse validates the artefact domain (e.g. "usercontent.example-usercontent.com" or
// "usercontent.localhost:8080"). Artefacts are served from <uuid>.<domain>[:port].
func Parse(scheme, hostport string) (Host, error) {
	scheme = strings.ToLower(strings.TrimSpace(scheme))
	if scheme != "http" && scheme != "https" {
		return Host{}, fmt.Errorf("renderhost: unsupported scheme %q", scheme)
	}
	name, port, err := splitHostPort(strings.TrimSpace(hostport))
	if err != nil {
		return Host{}, err
	}
	name = strings.ToLower(name)
	labels := strings.Split(name, ".")
	if len(labels) < 2 {
		return Host{}, fmt.Errorf("renderhost: artefact domain %q must have at least two labels", hostport)
	}
	for _, l := range labels {
		if !labelRe.MatchString(l) {
			return Host{}, fmt.Errorf("renderhost: invalid label %q in artefact domain %q", l, hostport)
		}
	}
	return Host{scheme: scheme, domain: name, port: port}, nil
}

// Domain returns the lowercase artefact domain without port.
func (h Host) Domain() string { return h.domain }

// Scheme returns the artefact origin scheme.
func (h Host) Scheme() string { return h.scheme }

// Origin returns the origin of one artefact: scheme://<artefactID>.<domain>[:port].
func (h Host) Origin(artefactID string) string {
	o := h.scheme + "://" + artefactID + "." + h.domain
	if h.port != "" {
		o += ":" + h.port
	}
	return o
}

// ArtefactID extracts the artefact ID from a request Host header. It only accepts exactly
// "<canonical-lowercase-uuid>.<domain>" with the configured port: no nested labels, no bare
// domain, no other ports, no suffix tricks.
func (h Host) ArtefactID(hostport string) (string, bool) {
	name, port, err := splitHostPort(hostport)
	if err != nil || port != h.port {
		return "", false
	}
	dot := strings.IndexByte(name, '.')
	if dot <= 0 {
		return "", false
	}
	label, rest := name[:dot], name[dot+1:]
	if !strings.EqualFold(rest, h.domain) || !artefactLabelRe.MatchString(label) {
		return "", false
	}
	return label, true
}

// CDNLabel is the label of the shared static-library origin cdn.<domain>. It can never be
// an artefact label: those are canonical lowercase UUIDs only.
const CDNLabel = "cdn"

// CDNOrigin returns the origin of the shared static-library host:
// scheme://cdn.<domain>[:port]. It serves only the platform's own runtime libraries.
func (h Host) CDNOrigin() string {
	o := h.scheme + "://" + CDNLabel + "." + h.domain
	if h.port != "" {
		o += ":" + h.port
	}
	return o
}

// IsCDNHost reports whether a request Host header is exactly "cdn.<domain>" with the
// configured port (case-insensitive): no nested labels, no other ports, no suffix tricks.
func (h Host) IsCDNHost(hostport string) bool {
	name, port, err := splitHostPort(hostport)
	if err != nil || port != h.port {
		return false
	}
	return strings.EqualFold(name, CDNLabel+"."+h.domain)
}

// IsUnderDomain reports whether hostport is the artefact domain or any subdomain of it
// (whatever its port, including trailing-dot FQDNs). Used to reject requests whose
// Host or Origin belongs to any artefact.
func (h Host) IsUnderDomain(hostport string) bool {
	if hostport == "" || strings.ContainsAny(hostport, "/*@ \t") || strings.HasPrefix(hostport, ".") {
		return false
	}
	name := hostport
	if i := strings.LastIndexByte(hostport, ':'); i >= 0 {
		name = hostport[:i]
		port := hostport[i+1:]
		n, convErr := strconv.Atoi(port)
		if convErr != nil || n <= 0 || n > 65535 || strconv.Itoa(n) != port {
			return false
		}
	}
	name = strings.ToLower(strings.TrimRight(name, "."))
	if name == "" {
		return false
	}
	return name == h.domain || strings.HasSuffix(name, "."+h.domain)
}

// ValidateSiteSeparation refuses configurations where the app and artefacts would be
// same-site (same registrable domain), which would re-enable cookie tossing and same-site
// requests from artefacts to the app.
func (h Host) ValidateSiteSeparation(appHostport string) error {
	appName, _, err := splitHostPort(appHostport)
	if err != nil {
		return fmt.Errorf("renderhost: invalid app host: %w", err)
	}
	appName = strings.ToLower(appName)
	if h.IsUnderDomain(appName) {
		return fmt.Errorf("renderhost: app host %q must not be inside the artefact domain %q", appName, h.domain)
	}
	if net.ParseIP(appName) != nil {
		return nil // an IP literal is its own site, never same-site with a domain
	}
	artSite, err := publicsuffix.EffectiveTLDPlusOne(h.domain)
	if err != nil {
		return fmt.Errorf("renderhost: cannot derive the site of artefact domain %q: %w", h.domain, err)
	}
	appSite, err := publicsuffix.EffectiveTLDPlusOne(appName)
	if err != nil {
		appSite = appName
	}
	if artSite == appSite {
		return fmt.Errorf("renderhost: artefact domain %q and app host %q share the site %q; use a separate registrable domain for artefacts", h.domain, appName, artSite)
	}
	return nil
}

func splitHostPort(hostport string) (name, port string, err error) {
	if hostport == "" {
		return "", "", errors.New("renderhost: empty host")
	}
	if strings.ContainsAny(hostport, "/*@ \t") || strings.HasPrefix(hostport, ".") || strings.HasSuffix(hostport, ".") {
		return "", "", fmt.Errorf("renderhost: invalid host %q", hostport)
	}
	name = hostport
	if i := strings.LastIndexByte(hostport, ':'); i >= 0 {
		name, port = hostport[:i], hostport[i+1:]
		n, convErr := strconv.Atoi(port)
		if convErr != nil || n <= 0 || n > 65535 || strconv.Itoa(n) != port {
			return "", "", fmt.Errorf("renderhost: invalid port in %q", hostport)
		}
	}
	if name == "" || strings.HasSuffix(name, ".") {
		return "", "", fmt.Errorf("renderhost: invalid host %q", hostport)
	}
	return name, port, nil
}

// WildcardSource returns the CSP host-source matching every artefact origin,
// e.g. "https://*.u.example-usercontent.com" (used as the app's frame-src).
func (h Host) WildcardSource() string {
	s := h.scheme + "://*." + h.domain
	if h.port != "" {
		s += ":" + h.port
	}
	return s
}
