package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFillWriteAndCheck(t *testing.T) {
	dir := t.TempDir()
	page := filepath.Join(dir, "content", "terms.md")
	_ = os.MkdirAll(filepath.Dir(page), 0o755)
	_ = os.WriteFile(page, []byte("Call [[PHONE]] or [[GAP]]. Literal \\[[x]].\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "data.json"), []byte(`{"t": "[[PHONE]]"}`), 0o644)
	vals := filepath.Join(t.TempDir(), "macros.json")
	_ = os.WriteFile(vals, []byte(`{"macros": {"PHONE": {"value": "+1 \"555\"", "source": "test"}, "GAP": {"needs": "owner"}}}`), 0o644)
	var out, errb bytes.Buffer
	if code := run([]string{"check", dir}, &out, &errb); code != 1 {
		t.Fatalf("check before: %d %s", code, out.String())
	}
	out.Reset()
	if code := run([]string{"fill", "-values", vals, "-require-source", "-write", dir}, &out, &errb); code != 1 {
		t.Fatalf("fill: %d %s %s", code, out.String(), errb.String())
	}
	got, _ := os.ReadFile(page)
	if string(got) != "Call +1 \"555\" or [[GAP]]. Literal \\[[x]].\n" {
		t.Fatalf("page %q", got)
	}
	js, _ := os.ReadFile(filepath.Join(dir, "data.json"))
	if string(js) != `{"t": "+1 \"555\""}` {
		t.Fatalf("json %q", js)
	}
	out.Reset()
	if code := run([]string{"fill", "-values", vals, "-final", "-write", dir}, &out, &errb); code != 1 || !strings.Contains(out.String(), "nothing written") {
		t.Fatalf("final with a gap: %d %s", code, out.String())
	}
	out.Reset()
	if code := run([]string{"report", "-values", vals, "-format", "md", dir}, &out, &errb); code != 1 || !strings.Contains(out.String(), "needs-owner") {
		t.Fatalf("report: %d %s", code, out.String())
	}
}
