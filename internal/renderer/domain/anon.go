package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
)

// AnonKeyHeader carries the random per-tab secret the Host Shell generates for an
// anonymous visitor. The artefact never sees it; it only lets the visitor own the
// DocumentDB documents it creates for the lifetime of the tab.
const AnonKeyHeader = "X-OA-Anon-Key"

var anonKeyRe = regexp.MustCompile(`^[A-Za-z0-9_-]{32,128}$`)

// AnonPrincipal derives the stable "anon:" pseudonym of an anonymous visitor on one
// artefact. The artefact ID is mixed in so the same key is unlinkable across
// artefacts. It returns "" when the key is missing or malformed.
func AnonPrincipal(artefactID, key string) string {
	if !anonKeyRe.MatchString(key) {
		return ""
	}
	sum := sha256.Sum256([]byte("oa-anon\x00" + artefactID + "\x00" + key))
	return "anon:" + hex.EncodeToString(sum[:16])
}
