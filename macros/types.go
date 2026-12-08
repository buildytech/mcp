package macros

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Value types of a macro.
const (
	TypeText      = "text"
	TypeMultiline = "multiline"
	TypeEmail     = "email"
	TypePhone     = "phone"
	TypeURL       = "url"
	TypeDate      = "date"
)

// Groups a site's variables are shown in.
const (
	GroupContacts   = "contacts"
	GroupLegal      = "legal"
	GroupRequisites = "requisites"
	GroupSEO        = "seo"
	GroupOther      = "other"
)

// Types and Groups list the known values, in display order.
var (
	Types  = []string{TypeText, TypeMultiline, TypeEmail, TypePhone, TypeURL, TypeDate}
	Groups = []string{GroupContacts, GroupLegal, GroupRequisites, GroupSEO, GroupOther}
)

// Name keywords. A keyword matches a whole token of the name (tokens are split at anything but letters and
// digits); a keyword that ends in "*" matches a token prefix (a word stem). Non-Latin keywords are written with
// escapes so the source stays ASCII.
var (
	kwEmail = []string{"EMAIL", "MAIL", "\u041f\u041e\u0427\u0422*"}                                                     // POCHT*
	kwPhone = []string{"PHONE", "TEL", "MOBILE", "\u0422\u0415\u041b\u0415\u0424\u041e\u041d*"}                          // TELEFON*
	kwURL   = []string{"URL", "LINK", "HREF", "WEBSITE", "\u0421\u0421\u042b\u041b\u041a*", "\u0421\u0410\u0419\u0422*"} // SSYLK*, SAYT*
	kwDate  = []string{"DATE", "\u0414\u0410\u0422\u0410", "\u0414\u0410\u0422\u042b"}                                   // DATA, DATY
	kwMulti = []string{"TEXT", "DESCRIPTION", "ABOUT", "BIO", "\u0422\u0415\u041a\u0421\u0422*", "\u041e\u041f\u0418\u0421\u0410\u041d*"}

	kwRequisites = []string{"BANK", "BIC", "BIK", "IBAN", "SWIFT", "ACCOUNT", "INN", "KPP", "OGRN", "REQUISITES",
		"\u0411\u0410\u041d\u041a*", "\u0411\u0418\u041a", "\u0421\u0427\u0401\u0422*", "\u0421\u0427\u0415\u0422*",
		"\u0420\u0410\u0421\u0427*", "\u041a\u041e\u0420\u0420*", "\u0418\u041d\u041d", "\u041a\u041f\u041f",
		"\u041e\u0413\u0420\u041d*", "\u0420\u0415\u041a\u0412\u0418\u0417\u0418\u0422*"}
	kwLegal = []string{"LEGAL", "COMPANY", "REGISTRY", "HOSTING", "DATACENTER", "DC", "EDITION", "POLICY", "LICENSE",
		"\u0420\u0415\u0415\u0421\u0422\u0420*", "\u0425\u041e\u0421\u0422\u0418\u041d\u0413*", "\u0426\u041e\u0414",
		"\u0420\u0415\u0414\u0410\u041a\u0426*", "\u041f\u041e\u041b\u0418\u0422\u0418\u041a*", "\u041e\u041f\u0415\u0420\u0410\u0422\u041e\u0420*",
		"\u041b\u0418\u0426\u0415\u041d\u0417*", "\u041a\u041e\u041c\u041f\u0410\u041d\u0418*"}
	kwContacts = []string{"ADDRESS", "CONTACT", "TELEGRAM", "VK", "WHATSAPP", "\u0410\u0414\u0420\u0415\u0421*", "\u041a\u041e\u041d\u0422\u0410\u041a\u0422*"}
	kwSEO      = []string{"SEO", "TITLE", "KEYWORDS", "OG", "META"}
	legalPaths = []string{"privacy", "terms", "consent", "cookies", "legal", "policy", "offer", "agreement"}
)

func tokens(name string) []string {
	return strings.FieldsFunc(strings.ToUpper(name), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

func hasKeyword(toks, kws []string) bool {
	for _, t := range toks {
		for _, k := range kws {
			if stem, ok := strings.CutSuffix(k, "*"); ok {
				if strings.HasPrefix(t, stem) {
					return true
				}
			} else if t == k {
				return true
			}
		}
	}
	return false
}

// InferType guesses a value type from the name and the context kinds the macro stands in (see Classify).
func InferType(name string, kinds []string) string {
	toks := tokens(name)
	switch {
	case hasKeyword(toks, kwEmail):
		return TypeEmail
	case hasKeyword(toks, kwPhone):
		return TypePhone
	case hasKeyword(toks, kwDate):
		return TypeDate
	case hasKeyword(toks, kwURL):
		return TypeURL
	}
	for _, k := range kinds {
		if k == CtxURL {
			return TypeURL
		}
	}
	if hasKeyword(toks, kwMulti) {
		return TypeMultiline
	}
	return TypeText
}

// InferGroup guesses the group from the name, then from where the macro is used (legal pages), then from its type.
func InferGroup(name, typ string, places []string) string {
	toks := tokens(name)
	switch {
	case hasKeyword(toks, kwRequisites):
		return GroupRequisites
	case hasKeyword(toks, kwLegal):
		return GroupLegal
	case typ == TypeEmail || typ == TypePhone || hasKeyword(toks, kwContacts):
		return GroupContacts
	case hasKeyword(toks, kwSEO):
		return GroupSEO
	}
	for _, p := range places {
		lp := strings.ToLower(p)
		for _, k := range legalPaths {
			if strings.Contains(lp, k) {
				return GroupLegal
			}
		}
	}
	return GroupOther
}

var (
	emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s.]+$`)
	phoneRe = regexp.MustCompile(`^\+?[0-9][0-9 ()\-]{4,24}$`)
)

// MaxValue is the longest value accepted (bytes).
const MaxValue = 4000

// Validate checks a value against its type. An empty value is valid (the macro stays unfilled).
func Validate(typ, v string) error {
	if v == "" {
		return nil
	}
	if !utf8.ValidString(v) {
		return errors.New("not valid UTF-8")
	}
	if len(v) > MaxValue {
		return errors.New("too long")
	}
	if strings.Contains(v, "[[") {
		return ErrValueHasMacro
	}
	if typ != TypeMultiline && strings.ContainsAny(v, "\r\n") {
		return errors.New("one line only")
	}
	if strings.TrimSpace(v) != v {
		return errors.New("no spaces at the start or the end")
	}
	switch typ {
	case TypeEmail:
		if !emailRe.MatchString(v) {
			return errors.New("not an email address")
		}
	case TypePhone:
		if !phoneRe.MatchString(v) {
			return errors.New("not a phone number (digits, spaces, (), -, an optional leading +)")
		}
	case TypeURL:
		if strings.HasPrefix(v, "/") && !strings.HasPrefix(v, "//") {
			return nil
		}
		u, err := url.Parse(v)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http" && u.Scheme != "mailto" && u.Scheme != "tel") || (u.Scheme != "mailto" && u.Scheme != "tel" && u.Host == "") {
			return errors.New("not a link: an https:// address or a path that starts with /")
		}
	case TypeDate:
		if _, err := time.Parse("02.01.2006", v); err == nil {
			return nil
		}
		if _, err := time.Parse("2006-01-02", v); err == nil {
			return nil
		}
		return errors.New("not a date: DD.MM.YYYY or YYYY-MM-DD")
	case TypeText, TypeMultiline, "":
	default:
		return errors.New("unknown type " + typ)
	}
	return nil
}

// Reapply replaces every old with repl in text when old occurs exactly want times (the count recorded when old was
// applied). Any other count means the text was edited since: nothing is replaced and ok is false.
func Reapply(text, old, repl string, want int) (string, bool) {
	if old == "" || want <= 0 || strings.Count(text, old) != want {
		return text, false
	}
	return strings.ReplaceAll(text, old, repl), true
}
