package macros

import (
	"path/filepath"
	"strings"
)

// Context kinds: where in the surrounding text a macro stands, which tells how a value must be
// written there.
const (
	CtxText     = "text"      // running text (Markdown, HTML text node)
	CtxHTMLAttr = "html-attr" // inside an HTML tag, in an attribute value
	CtxMeta     = "meta"      // inside a <meta>/<link>/<title> head element or front matter
	CtxURL      = "url"       // the target of a link: href/src, a Markdown (...) target, a URL
	CtxJSON     = "json"      // inside a string of a JSON file
	CtxCode     = "code"      // inside a string literal of Go or Rust source
)

// Classify returns the context kind of occ in src (the text of the file at path) and a Block
// hint: table-cell, heading, list-item, front-matter or paragraph.
func Classify(path, src string, occ Occurrence) (kind, block string) {
	line := lineOf(src, occ.Start)
	col := occ.Start - lineStartOf(src, occ.Start)
	before := line[:col]
	ext := strings.ToLower(filepath.Ext(path))

	block = "paragraph"
	trim := strings.TrimSpace(line)
	switch {
	case strings.HasPrefix(trim, "|"):
		block = "table-cell"
	case strings.HasPrefix(trim, "#"):
		block = "heading"
	case strings.HasPrefix(trim, "- "), strings.HasPrefix(trim, "* "), len(trim) > 2 && trim[0] >= '0' && trim[0] <= '9' && strings.Contains(trim[:3], "."):
		block = "list-item"
	}
	if inFrontMatter(src, occ.Start) {
		block = "front-matter"
	}

	switch ext {
	case ".json":
		return CtxJSON, block
	case ".go", ".rs":
		return CtxCode, block
	}
	// Inside an open tag?
	if lt := strings.LastIndex(before, "<"); lt >= 0 && !strings.Contains(before[lt:], ">") {
		tag := strings.ToLower(tagName(before[lt+1:]))
		attr := lastAttr(before[lt:])
		if attr == "href" || attr == "src" || attr == "action" || attr == "poster" || attr == "srcset" {
			return CtxURL, block
		}
		if tag == "meta" || tag == "link" {
			if attr == "content" && strings.Contains(strings.ToLower(before[lt:]), "property=\"og:url\"") {
				return CtxURL, block
			}
			return CtxMeta, block
		}
		return CtxHTMLAttr, block
	}
	if strings.HasSuffix(before, "](") || strings.HasSuffix(before, "](<") || strings.HasSuffix(before, "mailto:") || strings.HasSuffix(before, "tel:") ||
		strings.HasSuffix(before, "://") || strings.HasSuffix(before, "http://") || strings.HasSuffix(before, "https://") {
		return CtxURL, block
	}
	if block == "front-matter" {
		return CtxMeta, block
	}
	if strings.HasSuffix(strings.ToLower(strings.TrimSpace(before)), "<title>") {
		return CtxMeta, block
	}
	return CtxText, block
}

func lineStartOf(src string, at int) int {
	i := strings.LastIndexByte(src[:at], '\n')
	return i + 1
}

func lineOf(src string, at int) string {
	s := lineStartOf(src, at)
	e := strings.IndexByte(src[s:], '\n')
	if e < 0 {
		return src[s:]
	}
	return src[s : s+e]
}

func inFrontMatter(src string, at int) bool {
	if !strings.HasPrefix(src, "---\n") && !strings.HasPrefix(src, "---\r\n") {
		return false
	}
	end := strings.Index(src[4:], "\n---")
	return end >= 0 && at < 4+end
}

func tagName(s string) string {
	for i, r := range s {
		if r == ' ' || r == '\t' || r == '\n' || r == '/' {
			return s[:i]
		}
	}
	return s
}

// lastAttr returns the attribute whose value the end of tagText is inside (name="..."), or "".
func lastAttr(tagText string) string {
	q := strings.LastIndexAny(tagText, "\"'")
	if q < 0 {
		return ""
	}
	// An odd count of this quote char means the value is still open.
	if strings.Count(tagText, string(tagText[q]))%2 == 0 {
		return ""
	}
	open := strings.LastIndex(tagText[:q+1], "=")
	if open < 0 {
		return ""
	}
	j := open
	for j > 0 && tagText[j-1] != ' ' && tagText[j-1] != '\t' && tagText[j-1] != '\n' {
		j--
	}
	return strings.ToLower(tagText[j:open])
}
