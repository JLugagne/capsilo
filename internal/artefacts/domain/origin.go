package domain

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// OriginSource says through which channel an artefact or version was written. It is
// always set by the server, never by the caller.
type OriginSource string

const (
	OriginWeb     OriginSource = "web"
	OriginMCP     OriginSource = "mcp"
	OriginUpload  OriginSource = "upload"
	OriginExample OriginSource = "example"
	// OriginTemplateUpgrade marks versions published by merging a template change.
	OriginTemplateUpgrade OriginSource = "template-upgrade"
)

// Origin bounds.
const (
	MaxOriginProject    = 100
	MaxOriginRepository = 300
	MaxOriginBranch     = 200
	MaxOriginRequest    = 500
	MaxOriginLocalPath  = 500
)

var ErrInvalidOrigin = Wrap(ErrValidation, "INVALID_ORIGIN",
	"origin fields are bounded: project 100, repository 300, branch 200, request 500 and local_path 500 characters; commit is a 7 to 64 character hex hash")

var commitRe = regexp.MustCompile(`^[0-9a-f]{7,64}$`)

// Origin records where an artefact or a version came from. Source is set by the
// server; the other fields are declared by the client (an agent reads them from git
// and its working directory). Only owners and editors ever see an origin: it can name
// internal repositories and local paths.
type Origin struct {
	Source     OriginSource `json:"source"`
	Project    string       `json:"project,omitempty"`
	Repository string       `json:"repository,omitempty"`
	Branch     string       `json:"branch,omitempty"`
	Commit     string       `json:"commit,omitempty"`
	Request    string       `json:"request,omitempty"`
	LocalPath  string       `json:"local_path,omitempty"`
}

// IsZero reports whether nothing at all is recorded.
func (o Origin) IsZero() bool { return o == Origin{} }

// HasDeclared reports whether the client declared at least one field.
func (o Origin) HasDeclared() bool {
	o.Source = ""
	return !o.IsZero()
}

func cleanOriginText(raw string, maxLen int) (string, error) {
	s := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(raw, "")))
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) > maxLen {
		return "", ErrInvalidOrigin
	}
	return s, nil
}

// StripURLCredentials removes user information from a repository URL so that a remote
// such as https://user:token@host/repo never gets stored. scp-like remotes
// (git@host:org/repo) are kept as they carry no secret.
func StripURLCredentials(raw string) string {
	if !strings.Contains(raw, "://") {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	u.User = nil
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}

// NormalizeOrigin trims and bounds the declared fields, strips credentials from the
// repository URL and lowercases the commit. source replaces whatever Source holds.
// Errors: ErrInvalidOrigin.
func NormalizeOrigin(o Origin, source OriginSource) (Origin, error) {
	var err error
	out := Origin{Source: source}
	if out.Project, err = cleanOriginText(o.Project, MaxOriginProject); err != nil {
		return Origin{}, err
	}
	repo, err := cleanOriginText(o.Repository, MaxOriginRepository)
	if err != nil {
		return Origin{}, err
	}
	out.Repository = StripURLCredentials(repo)
	if out.Branch, err = cleanOriginText(o.Branch, MaxOriginBranch); err != nil {
		return Origin{}, err
	}
	commit := strings.ToLower(strings.TrimSpace(o.Commit))
	if commit != "" && !commitRe.MatchString(commit) {
		return Origin{}, ErrInvalidOrigin
	}
	out.Commit = commit
	if out.Request, err = cleanOriginText(o.Request, MaxOriginRequest); err != nil {
		return Origin{}, err
	}
	if out.LocalPath, err = cleanOriginText(o.LocalPath, MaxOriginLocalPath); err != nil {
		return Origin{}, err
	}
	if out.Project == "" {
		out.Project = ProjectFromRepository(out.Repository)
	}
	return out, nil
}

// NormalizeProject validates a project label set on its own (empty clears it).
func NormalizeProject(raw string) (string, error) {
	return cleanOriginText(raw, MaxOriginProject)
}

// ProjectFromRepository derives a project label from a repository URL or path: its
// last path element without .git ("git@github.com:acme/shop.git" -> "shop").
func ProjectFromRepository(repo string) string {
	repo = strings.TrimRight(strings.TrimSpace(repo), "/")
	if repo == "" {
		return ""
	}
	if i := strings.LastIndexAny(repo, "/:"); i >= 0 {
		repo = repo[i+1:]
	}
	repo = strings.TrimSuffix(repo, ".git")
	if len([]rune(repo)) > MaxOriginProject {
		return ""
	}
	return repo
}

// ProjectCount is one project label and how many artefacts carry it.
type ProjectCount struct {
	Name  string
	Count int
}
