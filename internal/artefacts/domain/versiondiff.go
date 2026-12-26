package domain

import (
	"bytes"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	udiff "github.com/aymanbagabas/go-udiff"
)

// Version labels and diff caps. A diff never holds more than DiffMaxLines lines nor
// DiffMaxBytes of line text; files larger than DiffMaxFileBytes are listed without hunks.
const (
	VersionLabelMaxRunes = 80
	DiffMaxFileBytes     = 512 << 10
	DiffMaxLines         = 5000
	DiffMaxBytes         = 1 << 20
	DiffMaxLineBytes     = 4 << 10
	diffContextLines     = 3
)

var (
	ErrInvalidVersionLabel = Wrap(ErrValidation, "INVALID_VERSION_LABEL", "version labels are at most 80 characters, without control characters")
	ErrInvalidDiffRange    = Wrap(ErrValidation, "INVALID_DIFF_RANGE", "versions to compare must be positive numbers")
)

// NormalizeVersionLabel trims a user-provided version label and validates it: at most
// VersionLabelMaxRunes runes, no control or bidirectional override characters. An
// empty result clears the label. Returns ErrInvalidVersionLabel otherwise.
func NormalizeVersionLabel(raw string) (string, error) {
	label := strings.TrimSpace(raw)
	if !utf8.ValidString(label) || utf8.RuneCountInString(label) > VersionLabelMaxRunes {
		return "", ErrInvalidVersionLabel
	}
	for _, r := range label {
		if unicode.IsControl(r) || isBidiControl(r) {
			return "", ErrInvalidVersionLabel
		}
	}
	return label, nil
}

func isBidiControl(r rune) bool {
	return (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) || r == 0x200E || r == 0x200F
}

// FileChangeStatus classifies one file of a VersionDiff.
type FileChangeStatus string

const (
	FileAdded         FileChangeStatus = "added"
	FileRemoved       FileChangeStatus = "removed"
	FileModified      FileChangeStatus = "modified"
	FileBinaryChanged FileChangeStatus = "binary_changed"
)

// DiffLineKind tells whether a diff line is context, added or removed.
type DiffLineKind string

const (
	DiffContext DiffLineKind = "context"
	DiffAdd     DiffLineKind = "add"
	DiffDelete  DiffLineKind = "delete"
)

// DiffLine is one line of a hunk, without its line terminator. Text is raw file
// content: clients must render it as text, never as markup.
type DiffLine struct {
	Kind DiffLineKind
	Text string
}

// DiffHunk is a unified diff hunk; FromLine and ToLine are 1-based (0 for an empty side).
type DiffHunk struct {
	FromLine  int
	FromCount int
	ToLine    int
	ToCount   int
	Lines     []DiffLine
}

// FileDiff describes how one file changed. Binary files and files over DiffMaxFileBytes
// carry no hunks; Truncated reports hunks cut by the diff caps.
type FileDiff struct {
	Path      string
	Status    FileChangeStatus
	Binary    bool
	TooLarge  bool
	Additions int
	Deletions int
	Hunks     []DiffHunk
	Truncated bool
}

// VersionDiff is the file-by-file difference between two versions; unchanged files are
// only counted.
type VersionDiff struct {
	From      int
	To        int
	Files     []FileDiff
	Unchanged int
	Truncated bool
}

type diffBudget struct {
	lines int
	bytes int
}

func (b *diffBudget) exhausted() bool { return b.lines <= 0 || b.bytes <= 0 }

// DiffVersionFiles computes the line diff between the files of two versions, sorted by
// path, within the DiffMaxLines / DiffMaxBytes budget.
func DiffVersionFiles(fromNum int, fromFiles []ArtefactFile, toNum int, toFiles []ArtefactFile) VersionDiff {
	before := make(map[string]ArtefactFile, len(fromFiles))
	for _, f := range fromFiles {
		before[f.Path] = f
	}
	after := make(map[string]ArtefactFile, len(toFiles))
	for _, f := range toFiles {
		after[f.Path] = f
	}
	paths := make([]string, 0, len(before)+len(after))
	for p := range before {
		paths = append(paths, p)
	}
	for p := range after {
		if _, ok := before[p]; !ok {
			paths = append(paths, p)
		}
	}
	slices.Sort(paths)

	out := VersionDiff{From: fromNum, To: toNum, Files: []FileDiff{}}
	budget := diffBudget{lines: DiffMaxLines, bytes: DiffMaxBytes}
	for _, p := range paths {
		oldF, hadOld := before[p]
		newF, hasNew := after[p]
		if hadOld && hasNew && oldF.SHA256 == newF.SHA256 && bytes.Equal(oldF.Content, newF.Content) {
			out.Unchanged++
			continue
		}
		fd := diffFile(p, oldF, hadOld, newF, hasNew, &budget)
		if fd.Truncated {
			out.Truncated = true
		}
		out.Files = append(out.Files, fd)
	}
	return out
}

func diffFile(p string, oldF ArtefactFile, hadOld bool, newF ArtefactFile, hasNew bool, budget *diffBudget) FileDiff {
	fd := FileDiff{Path: p, Status: FileModified, Hunks: []DiffHunk{}}
	switch {
	case !hadOld:
		fd.Status = FileAdded
	case !hasNew:
		fd.Status = FileRemoved
	}
	if (hadOld && !isDiffableText(oldF)) || (hasNew && !isDiffableText(newF)) {
		fd.Binary = true
		if fd.Status == FileModified {
			fd.Status = FileBinaryChanged
		}
		return fd
	}
	if len(oldF.Content) > DiffMaxFileBytes || len(newF.Content) > DiffMaxFileBytes {
		fd.TooLarge = true
		fd.Truncated = true
		return fd
	}
	oldText, newText := string(oldF.Content), string(newF.Content)
	ud, err := udiff.ToUnifiedDiff(p, p, oldText, udiff.Lines(oldText, newText), diffContextLines)
	if err != nil {
		fd.Truncated = true
		return fd
	}
	for _, h := range ud.Hunks {
		for _, l := range h.Lines {
			switch l.Kind {
			case udiff.Insert:
				fd.Additions++
			case udiff.Delete:
				fd.Deletions++
			}
		}
	}
	for _, h := range ud.Hunks {
		if budget.exhausted() {
			fd.Truncated = true
			break
		}
		hunk, cut := toDiffHunk(h, budget)
		fd.Hunks = append(fd.Hunks, hunk)
		if cut {
			fd.Truncated = true
		}
	}
	return fd
}

func toDiffHunk(h *udiff.Hunk, budget *diffBudget) (DiffHunk, bool) {
	out := DiffHunk{FromLine: h.FromLine, ToLine: h.ToLine, Lines: make([]DiffLine, 0, len(h.Lines))}
	cut := false
	for _, l := range h.Lines {
		switch l.Kind {
		case udiff.Insert:
			out.ToCount++
		case udiff.Delete:
			out.FromCount++
		default:
			out.FromCount++
			out.ToCount++
		}
	}
	if out.FromCount == 0 {
		out.FromLine = 0
	}
	if out.ToCount == 0 {
		out.ToLine = 0
	}
	for _, l := range h.Lines {
		if budget.exhausted() {
			return out, true
		}
		text := strings.TrimSuffix(strings.TrimSuffix(l.Content, "\n"), "\r")
		if len(text) > DiffMaxLineBytes {
			text = truncateUTF8(text, DiffMaxLineBytes)
			cut = true
		}
		budget.lines--
		budget.bytes -= len(text) + 1
		out.Lines = append(out.Lines, DiffLine{Kind: diffKind(l.Kind), Text: text})
	}
	return out, cut
}

func diffKind(k udiff.OpKind) DiffLineKind {
	switch k {
	case udiff.Insert:
		return DiffAdd
	case udiff.Delete:
		return DiffDelete
	default:
		return DiffContext
	}
}

func isDiffableText(f ArtefactFile) bool {
	if !strings.HasPrefix(f.MIMEType, "text/") && !searchableMIMEs[f.MIMEType] {
		return false
	}
	return utf8.Valid(f.Content) && bytes.IndexByte(f.Content, 0) < 0
}
