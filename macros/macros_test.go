package macros

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Names are written with \u escapes: the repository holds no Cyrillic text.
const (
	bank  = "\u0411\u0410\u041d\u041a"
	email = "EMAIL_\u041f\u0423\u0411"
)

func TestScanBasics(t *testing.T) {
	src := "a [[" + bank + "]] b [[x|def ault]]\nline2 \\[[no]] [[ -f x ]] [[]string] [[a, b]] [[1x]] [[ok-1.b]]"
	occ := Scan(src)
	var got []string
	for _, o := range occ {
		got = append(got, o.Raw)
	}
	want := []string{"[[" + bank + "]]", "[[x|def ault]]", "\\[[", "[[ok-1.b]]"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q want %q", got, want)
	}
	if !occ[1].HasDefault || occ[1].Default != "def ault" {
		t.Fatalf("default: %+v", occ[1])
	}
	if occ[2].Line != 2 || !occ[2].Escaped {
		t.Fatalf("escape: %+v", occ[2])
	}
	if occ[0].Line != 1 || occ[0].Col != 3 {
		t.Fatalf("pos: %+v", occ[0])
	}
	if n := Names(occ); len(n) != 3 {
		t.Fatalf("names %v", n)
	}
}

func TestEmptyDefaultAndUnclosed(t *testing.T) {
	occ := Scan("[[a|]] [[b|x\ny]] [[c|never")
	if len(occ) != 1 || !occ[0].HasDefault || occ[0].Default != "" {
		t.Fatalf("%+v", occ)
	}
}

func TestFill(t *testing.T) {
	src := "[[a]] [[b|dflt]] [[c]] [[b]] \\[[lit]]"
	r, err := Fill(src, Options{Values: map[string]string{"a": "A", "b": "B"}})
	if err != nil {
		t.Fatal(err)
	}
	if r.Out != "A B [[c]] B \\[[lit]]" {
		t.Fatalf("out %q", r.Out)
	}
	if len(r.Filled) != 3 || len(r.Unfilled) != 1 || len(r.Defaulted) != 0 {
		t.Fatalf("%+v", r)
	}
	r2, _ := Fill(src, Options{Values: map[string]string{"a": "A"}})
	if r2.Out != "A dflt [[c]] [[b]] \\[[lit]]" || len(r2.Defaulted) != 1 {
		t.Fatalf("default: %q", r2.Out)
	}
	r3, _ := Fill(src, Options{Values: map[string]string{"a": "A"}, NoDefaults: true})
	if len(r3.Unfilled) != 3 {
		t.Fatalf("no-defaults: %+v", r3)
	}
}

func TestIdempotentAndFinal(t *testing.T) {
	src := "x [[a]] \\[[keep]] [[z]]"
	opt := Options{Values: map[string]string{"a": "A"}}
	one, _ := Fill(src, opt)
	two, _ := Fill(one.Out, opt)
	if one.Out != two.Out || two.Changed {
		t.Fatalf("not idempotent: %q vs %q", one.Out, two.Out)
	}
	opt.Final = true
	fin, _ := Fill(one.Out, opt)
	if fin.Out != "x A [[keep]] [[z]]" {
		t.Fatalf("final %q", fin.Out)
	}
}

func TestValueWithMacroRejected(t *testing.T) {
	if _, err := Fill("[[a]]", Options{Values: map[string]string{"a": "[[b]]"}}); err == nil {
		t.Fatal("want error")
	}
	// A default that would produce a macro is refused too.
	if _, err := Fill("[[a|[[b]]", Options{}); err == nil {
		t.Fatal("want error for a default with [[")
	}
}

func TestEscapers(t *testing.T) {
	j := EscaperFor("a.json")("a\"b\n")
	if j != `a\"b\n` {
		t.Fatal(j)
	}
	if j := EscaperFor("a.json")("<a&b>"); j != "<a&b>" {
		t.Fatal(j)
	}
	if EscaperFor("a.md") != nil {
		t.Fatal("md is verbatim")
	}
	if EscaperFor("a.html")("<&>") != "&lt;&amp;&gt;" {
		t.Fatal("html")
	}
	if EscaperFor("a.go")("a\"b") != `a\"b` {
		t.Fatal("go")
	}
}

func TestValuesFile(t *testing.T) {
	v, err := ParseValues([]byte(`{"macros": {"a": "x", "b": {"value": "y", "source": "s"}, "c": {"needs": "owner"}, "d": {"value": ""}}}`))
	if err != nil {
		t.Fatal(err)
	}
	u, un := v.Usable(true)
	if u["b"] != "y" || len(u) != 1 || len(un) != 2 || un[0] != "a" || un[1] != "d" {
		t.Fatalf("%v %v", u, un)
	}
	if g := v.Gaps(); len(g) != 1 || g["c"] != "owner" {
		t.Fatalf("%v", g)
	}
	flat, err := ParseValues([]byte(`{"a": "x"}`))
	if err != nil || flat["a"].Value != "x" {
		t.Fatalf("%v %v", flat, err)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct {
		path, src, kind, block string
	}{
		{"a.md", "plain [[x]] text", CtxText, "paragraph"},
		{"a.md", "| A | [[x]] |", CtxText, "table-cell"},
		{"a.md", "see [site](https://[[x]]/a)", CtxURL, "paragraph"},
		{"a.md", "<a href=\"[[x]]\">t</a>", CtxURL, "paragraph"},
		{"a.md", "<div title=\"[[x]]\">", CtxHTMLAttr, "paragraph"},
		{"a.html", "<meta name=\"description\" content=\"[[x]]\">", CtxMeta, "paragraph"},
		{"a.md", "---\ntitle: [[x]]\n---\nbody", CtxMeta, "front-matter"},
		{"a.json", `{"k": "[[x]]"}`, CtxJSON, "paragraph"},
		{"a.go", `const c = "[[x]]"`, CtxCode, "paragraph"},
		{"a.md", "# Head [[x]]", CtxText, "heading"},
	}
	for _, c := range cases {
		occ := Scan(c.src)
		if len(occ) != 1 {
			t.Fatalf("%q: %d occ", c.src, len(occ))
		}
		k, b := Classify(c.path, c.src, occ[0])
		if k != c.kind || b != c.block {
			t.Errorf("%q: got %s/%s want %s/%s", c.src, k, b, c.kind, c.block)
		}
	}
}

func TestSummarize(t *testing.T) {
	src := "[[a]] [[b|d]] [[c]] [[a]]"
	var pl []Place
	for _, o := range Scan(src) {
		pl = append(pl, Place{Where: "f", Occ: o})
	}
	v := Values{"a": {Value: "1", HasValue: true, Source: "s"}, "c": {Needs: "owner"}}
	rows := Summarize(pl, v, true)
	st := map[string]string{}
	for _, r := range rows {
		st[r.Name] = r.Status
	}
	if st["a"] != StatusFilled || st["b"] != StatusDefault || st["c"] != StatusNeedsOwner {
		t.Fatalf("%v", st)
	}
	if rows[0].Count != 2 {
		t.Fatalf("%+v", rows[0])
	}
}

func TestTOMLHeadersAreNotMacros(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "Cargo.toml"), []byte("[package]\nname = \"[[NAME]]\"\n\n[[bin]]\nname = \"x\"\n"), 0o644)
	files, err := ScanTree([]string{dir}, WalkOptions{})
	if err != nil || len(files) != 1 || len(files[0].Occurrences) != 1 || files[0].Occurrences[0].Name != "NAME" {
		t.Fatalf("%v %+v", err, files)
	}
}
