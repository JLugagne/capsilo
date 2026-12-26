// Package zipbundle converts between flat file bundles and zip archives without ever
// touching the filesystem. Expand is built for untrusted uploads: it bounds the entry
// count and the real (not declared) uncompressed sizes, and refuses traversal paths,
// symlinks and duplicates.
package zipbundle

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"io/fs"
	"path"
	"strings"
	"time"
)

var (
	ErrInvalidArchive = errors.New("not a valid zip archive or no files in it")
	ErrInvalidPath    = errors.New("zip entry has an unsafe or duplicate path")
	ErrTooManyEntries = errors.New("zip archive has too many entries")
	ErrFileTooLarge   = errors.New("zip entry exceeds the maximum file size")
	ErrTotalTooLarge  = errors.New("zip archive exceeds the maximum uncompressed size")
)

// Limits bound what Expand accepts. Sizes are uncompressed bytes.
type Limits struct {
	MaxEntries    int
	MaxFileBytes  int64
	MaxTotalBytes int64
}

// File is one bundle entry; Path is slash-separated and relative.
type File struct {
	Path    string
	Content []byte
}

// Expand reads every regular file of an in-memory zip archive. macOS and Windows junk
// entries are skipped, and a single top-level folder shared by every file is stripped
// so that zipping a folder or its contents gives the same bundle. Errors wrap one of
// the package's sentinel errors with the offending entry name.
func Expand(data []byte, l Limits) ([]File, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errors.Join(ErrInvalidArchive, err)
	}
	if len(zr.File) > 4*l.MaxEntries+16 {
		return nil, ErrTooManyEntries
	}
	seen := map[string]bool{}
	var (
		files []File
		total int64
	)
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || isJunk(f.Name) {
			continue
		}
		if !f.Mode().IsRegular() || !safePath(f.Name) || seen[f.Name] {
			return nil, errors.Join(ErrInvalidPath, errors.New(f.Name))
		}
		seen[f.Name] = true
		if len(files) >= l.MaxEntries {
			return nil, ErrTooManyEntries
		}
		content, err := readEntry(f, l.MaxFileBytes, l.MaxTotalBytes-total)
		if err != nil {
			return nil, errors.Join(err, errors.New(f.Name))
		}
		total += int64(len(content))
		files = append(files, File{Path: f.Name, Content: content})
	}
	if len(files) == 0 {
		return nil, ErrInvalidArchive
	}
	return stripCommonRoot(files), nil
}

func readEntry(f *zip.File, maxFile, remaining int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, errors.Join(ErrInvalidArchive, err)
	}
	defer func() { _ = rc.Close() }()
	limit := min(maxFile, remaining)
	content, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, errors.Join(ErrInvalidArchive, err)
	}
	if int64(len(content)) > limit {
		if limit == maxFile {
			return nil, ErrFileTooLarge
		}
		return nil, ErrTotalTooLarge
	}
	return content, nil
}

func isJunk(name string) bool {
	base := path.Base(name)
	return strings.HasPrefix(name, "__MACOSX/") || base == ".DS_Store" || base == "Thumbs.db"
}

func safePath(name string) bool {
	if name == "" || strings.ContainsAny(name, "\\\x00") || strings.HasPrefix(name, "/") {
		return false
	}
	for _, seg := range strings.Split(name, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

func stripCommonRoot(files []File) []File {
	root, _, ok := strings.Cut(files[0].Path, "/")
	if !ok {
		return files
	}
	prefix := root + "/"
	for _, f := range files {
		if !strings.HasPrefix(f.Path, prefix) {
			return files
		}
	}
	for i := range files {
		files[i].Path = strings.TrimPrefix(files[i].Path, prefix)
	}
	return files
}

// Write streams files as a deflated zip archive, every entry stamped with modified.
func Write(w io.Writer, files []File, modified time.Time) error {
	zw := zip.NewWriter(w)
	for _, f := range files {
		h := &zip.FileHeader{Name: f.Path, Method: zip.Deflate, Modified: modified}
		h.SetMode(fs.FileMode(0o644))
		fw, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		if _, err := fw.Write(f.Content); err != nil {
			return err
		}
	}
	return zw.Close()
}
