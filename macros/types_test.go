package macros

import (
	"strings"
	"testing"
)

// Cyrillic names are written with escapes (the repository holds no Cyrillic text).
func TestInferTypeAndGroup(t *testing.T) {
	cases := []struct {
		name, typ, group string
		places           []string
	}{
		{"EMAIL_\u041f\u0423\u0411\u041b\u0418\u0427\u041d\u042b\u0419", TypeEmail, GroupContacts, nil},
		{"\u0414\u0410\u0422\u0410_\u0420\u0415\u0414\u0410\u041a\u0426\u0418\u0418", TypeDate, GroupLegal, nil},
		{"\u0414\u0410\u0422\u0410_\u0417\u0410\u041f\u0423\u0421\u041a\u0410_\u0424\u041e\u0420\u041c", TypeDate, GroupLegal, []string{"database/content/pages/privacy.md:116"}},
		{"\u041d\u041e\u041c\u0415\u0420_\u0412_\u0420\u0415\u0415\u0421\u0422\u0420\u0415", TypeText, GroupLegal, nil},
		{"\u0425\u041e\u0421\u0422\u0418\u041d\u0413", TypeText, GroupLegal, nil},
		{"\u0410\u0414\u0420\u0415\u0421_\u0426\u041e\u0414", TypeText, GroupLegal, nil},
		{"\u0411\u0410\u041d\u041a", TypeText, GroupRequisites, nil},
		{"\u0411\u0418\u041a", TypeText, GroupRequisites, nil},
		{"\u0420\u0410\u0421\u0427\u0401\u0422\u041d\u042b\u0419_\u0421\u0427\u0401\u0422", TypeText, GroupRequisites, nil},
		{"\u041a\u041e\u0420\u0420_\u0421\u0427\u0401\u0422", TypeText, GroupRequisites, nil},
		{"\u0421\u0421\u042b\u041b\u041a\u0410_\u041d\u0410_\u0424\u0410\u0419\u041b_\u0420\u0415\u041a\u0412\u0418\u0417\u0418\u0422\u041e\u0412", TypeURL, GroupRequisites, nil},
		{"PHONE_MAIN", TypePhone, GroupContacts, nil},
		{"SEO_TITLE", TypeText, GroupSEO, nil},
		{"ABOUT_TEXT", TypeMultiline, GroupOther, nil},
		{"HOTEL_NAME", TypeText, GroupOther, nil},
	}
	for _, c := range cases {
		typ := InferType(c.name, nil)
		if typ != c.typ {
			t.Errorf("%s: type %s want %s", c.name, typ, c.typ)
		}
		if g := InferGroup(c.name, typ, c.places); g != c.group {
			t.Errorf("%s: group %s want %s", c.name, g, c.group)
		}
	}
	if InferType("PARTNER", []string{CtxText, CtxURL}) != TypeURL {
		t.Error("a macro in a link target is a url")
	}
}

func TestValidate(t *testing.T) {
	ok := [][2]string{{TypeEmail, "info@example.org"}, {TypePhone, "+7 (900) 000-00-00"}, {TypeURL, "https://example.org/a"},
		{TypeURL, "/media/a.pdf"}, {TypeDate, "01.12.2026"}, {TypeDate, "2026-12-01"}, {TypeMultiline, "a\nb"}, {TypeText, ""}}
	for _, c := range ok {
		if err := Validate(c[0], c[1]); err != nil {
			t.Errorf("%v: %v", c, err)
		}
	}
	bad := [][2]string{{TypeEmail, "nope"}, {TypePhone, "call me"}, {TypeURL, "javascript:alert(1)"}, {TypeURL, "//evil"},
		{TypeDate, "31.02.2026"}, {TypeText, "a\nb"}, {TypeText, " x"}, {TypeText, "[[X]]"}, {"weird", "x"}, {TypeText, strings.Repeat("a", MaxValue+1)}}
	for _, c := range bad {
		if Validate(c[0], c[1]) == nil {
			t.Errorf("%v: want an error", c)
		}
	}
}

func TestReapply(t *testing.T) {
	if out, ok := Reapply("a OLD b OLD", "OLD", "NEW", 2); !ok || out != "a NEW b NEW" {
		t.Fatal(out)
	}
	if _, ok := Reapply("a OLD b", "OLD", "NEW", 2); ok {
		t.Fatal("a changed count must refuse")
	}
}

func TestDocRoundTripAndRegistry(t *testing.T) {
	src := []byte(`{"macros": {"A": {"value": "x", "source": "s"}, "B": {"needs": "owner", "type": "email"}, "C": "y"},
		"applied": {"C": {"value": "y", "places": {"f.md": 2}}}}`)
	d, err := ParseDoc(src)
	if err != nil {
		t.Fatal(err)
	}
	if d.Applied["C"].Places["f.md"] != 2 || d.Macros["B"].Type != TypeEmail {
		t.Fatalf("%+v", d)
	}
	out, _ := d.Marshal()
	d2, err := ParseDoc(out)
	if err != nil || d2.Macros["A"].Source != "s" || d2.Applied["C"].Value != "y" {
		t.Fatalf("%s %v", out, err)
	}
	text := "[[A]] [[B]] [[B]] [[D|dd]]"
	var pl []Place
	for _, o := range Scan(text) {
		pl = append(pl, Place{Where: "page.md", Occ: o})
	}
	vars := Registry(pl, d)
	st := map[string]Var{}
	for _, v := range vars {
		st[v.Name] = v
	}
	if st["A"].Status != VarFilled || st["B"].Status != VarEmpty || st["B"].Count != 2 || st["C"].Status != VarApplied ||
		st["C"].AppliedCount != 2 || st["D"].Default != "dd" || st["B"].Group != GroupContacts {
		t.Fatalf("%+v", st)
	}
	bare, _ := ParseDoc([]byte(`{"X": "1"}`))
	if bare.Macros["X"].Value != "1" {
		t.Fatal("bare map")
	}
}
