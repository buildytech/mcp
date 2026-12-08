package macros

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// DefaultExts are the file types the repo mode reads: text a site keeps its copy in.
var DefaultExts = []string{".md", ".markdown", ".html", ".htm", ".gohtml", ".tmpl", ".txt", ".json", ".yaml", ".yml", ".toml", ".xml", ".go", ".rs"}

// DefaultSkipDirs are directories the repo mode never enters.
var DefaultSkipDirs = []string{".git", "node_modules", "vendor", "target", "dist", "build", "out", ".next"}

// WalkOptions selects the files of a tree.
type WalkOptions struct {
	// Exts are file extensions with the dot (nil: DefaultExts). A file given by name is always read.
	Exts []string
	// SkipDirs are directory names that are not entered (nil: DefaultSkipDirs).
	SkipDirs []string
	// Exclude are glob patterns (path.Match) matched against the path relative to its root and
	// against the base name.
	Exclude []string
	// MaxSize skips larger files (0: 4 MiB).
	MaxSize int64
}

// File is a file of a tree and what it holds.
type File struct {
	// Path is where the file is on disk; Rel is its path under the root it was found by.
	Path string `json:"path"`
	Rel  string `json:"rel"`
	// Occurrences are the macros and escapes in it.
	Occurrences []Occurrence `json:"occurrences"`
	text        string
}

// ScanTree reads the roots (files or directories) and returns the files that contain a macro or
// an escape, sorted by path.
func ScanTree(roots []string, o WalkOptions) ([]File, error) {
	exts := o.Exts
	if exts == nil {
		exts = DefaultExts
	}
	skip := o.SkipDirs
	if skip == nil {
		skip = DefaultSkipDirs
	}
	max := o.MaxSize
	if max == 0 {
		max = 4 << 20
	}
	var out []File
	for _, root := range roots {
		info, err := os.Stat(root)
		if err != nil {
			return nil, err
		}
		visit := func(p, rel string, explicit bool) error {
			if !explicit && !hasExt(p, exts) {
				return nil
			}
			if excluded(rel, o.Exclude) {
				return nil
			}
			fi, err := os.Stat(p)
			if err != nil || fi.Size() > max {
				return nil
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			if bytes.IndexByte(data, 0) >= 0 || !bytes.Contains(data, []byte("[[")) {
				return nil
			}
			occ := Scan(string(data))
			if len(occ) == 0 {
				return nil
			}
			occ = dropTOMLHeaders(p, occ)
			if len(occ) == 0 {
				return nil
			}
			for i := range occ {
				occ[i].Kind, occ[i].Block = Classify(p, string(data), occ[i])
			}
			out = append(out, File{Path: p, Rel: filepath.ToSlash(rel), Occurrences: occ, text: string(data)})
			return nil
		}
		if !info.IsDir() {
			if err := visit(root, filepath.Base(root), true); err != nil {
				return nil, err
			}
			continue
		}
		err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, p)
			if d.IsDir() {
				if p != root && containsStr(skip, d.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			return visit(p, rel, false)
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

func hasExt(p string, exts []string) bool {
	e := strings.ToLower(filepath.Ext(p))
	return containsStr(exts, e)
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func excluded(rel string, patterns []string) bool {
	rel = filepath.ToSlash(rel)
	for _, p := range patterns {
		if ok, _ := filepath.Match(p, rel); ok {
			return true
		}
		if ok, _ := filepath.Match(p, filepath.Base(rel)); ok {
			return true
		}
	}
	return false
}

// EscaperFor returns the escaper for the kind of file a macro stands in: a JSON string for
// .json, a quoted string for .go and .rs, HTML text for markup; nil (verbatim) for the rest,
// Markdown included.
func EscaperFor(path string) Escaper {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".json":
		return func(s string) string {
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetEscapeHTML(false)
			_ = enc.Encode(s)
			b := bytes.TrimRight(buf.Bytes(), "\n")
			return string(b[1 : len(b)-1])
		}
	case ".go", ".rs":
		return func(s string) string {
			q := strconv.Quote(s)
			return q[1 : len(q)-1]
		}
	case ".html", ".htm", ".gohtml", ".tmpl", ".xml":
		return html.EscapeString
	}
	return nil
}

// FileResult is the outcome of filling one file.
type FileResult struct {
	Path string `json:"path"`
	Rel  string `json:"rel"`
	Result
}

// FillTree fills the macros of the files found by ScanTree. It writes nothing; the caller decides
// (WriteResults) so a dry run and a failed value check touch no file.
func FillTree(files []File, o Options) ([]FileResult, error) {
	var out []FileResult
	for _, f := range files {
		opts := o
		opts.Escape = EscaperFor(f.Path)
		r, err := Fill(f.text, opts)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Path, err)
		}
		out = append(out, FileResult{Path: f.Path, Rel: f.Rel, Result: r})
	}
	return out, nil
}

// WriteResults writes the changed files: in place (outDir empty) or under outDir at their
// relative path. Files that did not change are not written. It returns the paths written.
func WriteResults(results []FileResult, outDir string) ([]string, error) {
	var written []string
	for _, r := range results {
		if !r.Changed {
			continue
		}
		dst := r.Path
		mode := os.FileMode(0o644)
		if fi, err := os.Stat(r.Path); err == nil {
			mode = fi.Mode().Perm()
		}
		if outDir != "" {
			dst = filepath.Join(outDir, filepath.FromSlash(r.Rel))
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return written, err
			}
		}
		if err := os.WriteFile(dst, []byte(r.Out), mode); err != nil {
			return written, err
		}
		written = append(written, dst)
	}
	return written, nil
}

// dropTOMLHeaders removes TOML array-of-tables headers ("[[bin]]" alone on its line) from the uses of a .toml file:
// they are syntax, not macros.
func dropTOMLHeaders(path string, occ []Occurrence) []Occurrence {
	if strings.ToLower(filepath.Ext(path)) != ".toml" {
		return occ
	}
	out := occ[:0]
	for _, o := range occ {
		if !o.Escaped && strings.TrimSpace(o.Context) == o.Raw {
			continue
		}
		out = append(out, o)
	}
	return out
}
