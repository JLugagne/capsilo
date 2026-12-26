package domain

import (
	"errors"
	"fmt"
	"strings"
)

// SkillFile is one file of a skill; Path is relative to the skill root (e.g. "SKILL.md").
type SkillFile struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// Skill is the companion Claude skill distributed by the server.
// Version is always the server version.
type Skill struct {
	Name        string
	Version     string
	Description string
	Files       []SkillFile
}

// SkillMDPath is the path of the skill entry point inside a skill.
const SkillMDPath = "SKILL.md"

// SkillResourceURI returns the MCP resource URI of one skill file.
func SkillResourceURI(skillName, path string) string {
	return "skill://" + skillName + "/" + path
}

// SameVersion reports whether two versions are equal after trimming spaces and a leading "v".
// An empty version never matches.
func SameVersion(a, b string) bool {
	na := strings.TrimPrefix(strings.TrimSpace(a), "v")
	nb := strings.TrimPrefix(strings.TrimSpace(b), "v")
	return na != "" && na == nb
}

var errNoFrontmatter = errors.New("skill: SKILL.md has no YAML frontmatter")

type mdLine struct {
	text string // without line ending
	eol  string // "", "\n" or "\r\n"
}

func splitLines(s string) []mdLine {
	var out []mdLine
	for len(s) > 0 {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			out = append(out, mdLine{text: s})
			break
		}
		text, eol := s[:i], "\n"
		if strings.HasSuffix(text, "\r") {
			text, eol = text[:len(text)-1], "\r\n"
		}
		out = append(out, mdLine{text: text, eol: eol})
		s = s[i+1:]
	}
	return out
}

// frontmatterEnd returns the index of the closing "---" line; the opening one is line 0.
func frontmatterEnd(lines []mdLine) (int, error) {
	if len(lines) == 0 || strings.TrimRight(lines[0].text, " \t") != "---" {
		return 0, errNoFrontmatter
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimRight(lines[i].text, " \t") == "---" {
			return i, nil
		}
	}
	return 0, errors.New("skill: SKILL.md frontmatter is not terminated")
}

func indentOf(s string) string {
	return s[:len(s)-len(strings.TrimLeft(s, " \t"))]
}

func isBlank(s string) bool { return strings.TrimSpace(s) == "" }

// StampSkillVersion sets metadata.version in the YAML frontmatter of a SKILL.md.
// It creates the metadata map when absent and replaces an existing version; every
// other byte is preserved. CRLF line endings are tolerated: inserted lines reuse the
// ending of the frontmatter. An inline metadata map (metadata: {...}) is rejected.
func StampSkillVersion(skillMD, version string) (string, error) {
	if version == "" {
		return "", errors.New("skill: version must not be empty")
	}
	if strings.ContainsAny(version, "\"\\\r\n\t") {
		return "", fmt.Errorf("skill: invalid version %q", version)
	}
	lines := splitLines(skillMD)
	closing, err := frontmatterEnd(lines)
	if err != nil {
		return "", err
	}
	eol := lines[0].eol
	if eol == "" {
		eol = "\n"
	}
	stamped := func(indent string) mdLine {
		return mdLine{text: indent + `version: "` + version + `"`, eol: eol}
	}

	metaIdx := -1
	for i := 1; i < closing; i++ {
		t := lines[i].text
		if strings.HasPrefix(t, "metadata:") {
			rest := strings.TrimSpace(strings.TrimPrefix(t, "metadata:"))
			if rest != "" && !strings.HasPrefix(rest, "#") {
				return "", errors.New("skill: inline metadata value is not supported")
			}
			metaIdx = i
			break
		}
	}

	var out []mdLine
	switch {
	case metaIdx < 0:
		out = append(out, lines[:closing]...)
		out = append(out, mdLine{text: "metadata:", eol: eol}, stamped("  "))
		out = append(out, lines[closing:]...)
	default:
		childIndent := ""
		end := metaIdx + 1 // exclusive end of the metadata block
		for ; end < closing; end++ {
			t := lines[end].text
			if isBlank(t) {
				continue
			}
			if indentOf(t) == "" {
				break
			}
			if childIndent == "" {
				childIndent = indentOf(t)
			}
		}
		if childIndent == "" {
			childIndent = "  "
		}
		replaced := -1
		for i := metaIdx + 1; i < end; i++ {
			t := lines[i].text
			if indentOf(t) == childIndent && strings.HasPrefix(t[len(childIndent):], "version:") {
				replaced = i
				break
			}
		}
		out = append(out, lines[:metaIdx+1]...)
		if replaced < 0 {
			out = append(out, stamped(childIndent))
			out = append(out, lines[metaIdx+1:]...)
		} else {
			out = append(out, lines[metaIdx+1:replaced]...)
			line := stamped(childIndent)
			line.eol = lines[replaced].eol
			out = append(out, line)
			out = append(out, lines[replaced+1:]...)
		}
	}

	var b strings.Builder
	for _, l := range out {
		b.WriteString(l.text)
		b.WriteString(l.eol)
	}
	return b.String(), nil
}

// SkillDescription extracts the top-level "description" value from the SKILL.md frontmatter.
// It supports plain, quoted and folded/literal block scalars.
func SkillDescription(skillMD string) (string, error) {
	lines := splitLines(skillMD)
	closing, err := frontmatterEnd(lines)
	if err != nil {
		return "", err
	}
	for i := 1; i < closing; i++ {
		t := lines[i].text
		if !strings.HasPrefix(t, "description:") {
			continue
		}
		val := strings.TrimSpace(strings.TrimPrefix(t, "description:"))
		if val != "" && !strings.HasPrefix(val, ">") && !strings.HasPrefix(val, "|") {
			if len(val) >= 2 && (val[0] == '"' && val[len(val)-1] == '"' || val[0] == '\'' && val[len(val)-1] == '\'') {
				val = val[1 : len(val)-1]
			}
			return val, nil
		}
		sep := " "
		if strings.HasPrefix(val, "|") {
			sep = "\n"
		}
		var parts []string
		for j := i + 1; j < closing; j++ {
			if !isBlank(lines[j].text) && indentOf(lines[j].text) == "" {
				break
			}
			parts = append(parts, strings.TrimSpace(lines[j].text))
		}
		desc := strings.TrimSpace(strings.Join(parts, sep))
		if desc == "" {
			return "", errors.New("skill: empty description in frontmatter")
		}
		return desc, nil
	}
	return "", errors.New("skill: frontmatter has no description")
}
