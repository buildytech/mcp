// Command macros finds and fills [[name]] inserts in a site's files or, through MCP, in a running
// BuildY managed site. See package github.com/buildytech/mcp/macros for the syntax.
//
//	macros list   [-json] [-ext .md,.json] [-exclude glob] PATH...
//	macros report -values FILE [-require-source] [-format table|md|json] PATH...
//	macros fill   -values FILE [-require-source] [-no-defaults] [-final] [-write | -out DIR] PATH...
//	macros check  [-values FILE] [-require-source] PATH...
//	macros remote list|report|fill -url https://site/mcp -token-env VAR [-values FILE] [-apply]
//
// fill is a dry run until -write (in place) or -out DIR is given. Exit status: 0 done, 1 a
// macro is left unfilled (fill with -final, check), 2 a usage or I/O error.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/buildytech/mcp/macros"
)

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, out, errw io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(errw, "usage: macros list|report|fill|check|remote ... (see package docs)")
		return 2
	}
	var code int
	var err error
	switch args[0] {
	case "list":
		code, err = cmdList(args[1:], out)
	case "report":
		code, err = cmdReport(args[1:], out)
	case "fill":
		code, err = cmdFill(args[1:], out)
	case "check":
		code, err = cmdCheck(args[1:], out)
	case "remote":
		code, err = cmdRemote(args[1:], out)
	default:
		err = fmt.Errorf("unknown command %q", args[0])
		code = 2
	}
	if err != nil {
		fmt.Fprintln(errw, "macros:", err)
		if code == 0 {
			code = 2
		}
	}
	return code
}

type fileFlags struct {
	exts    string
	exclude multi
}

func (f *fileFlags) register(fs *flag.FlagSet) {
	fs.StringVar(&f.exts, "ext", "", "comma-separated file extensions to read (default: text types of a site)")
	fs.Var(&f.exclude, "exclude", "glob to skip (path or base name); repeatable")
}

func (f *fileFlags) walk() macros.WalkOptions {
	o := macros.WalkOptions{Exclude: f.exclude}
	if f.exts != "" {
		for _, e := range strings.Split(f.exts, ",") {
			e = strings.ToLower(strings.TrimSpace(e))
			if e != "" && !strings.HasPrefix(e, ".") {
				e = "." + e
			}
			o.Exts = append(o.Exts, e)
		}
	}
	return o
}

func parse(fs *flag.FlagSet, args []string) error {
	fs.SetOutput(io.Discard)
	return fs.Parse(args)
}

func cmdList(args []string, out io.Writer) (int, error) {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	var ff fileFlags
	ff.register(fs)
	asJSON := fs.Bool("json", false, "machine-readable output")
	if err := parse(fs, args); err != nil {
		return 2, err
	}
	if fs.NArg() == 0 {
		return 2, errors.New("list: give a file or directory")
	}
	files, err := macros.ScanTree(fs.Args(), ff.walk())
	if err != nil {
		return 2, err
	}
	if *asJSON {
		return 0, writeJSON(out, map[string]any{"files": files})
	}
	for _, f := range files {
		for _, o := range f.Occurrences {
			kind := o.Raw
			if o.Escaped {
				kind = "escape " + o.Raw
			}
			fmt.Fprintf(out, "%s:%d:%d\t%s\n", f.Path, o.Line, o.Col, kind)
		}
	}
	return 0, nil
}

type valueFlags struct {
	values        string
	requireSource bool
}

func (v *valueFlags) register(fs *flag.FlagSet) {
	fs.StringVar(&v.values, "values", "", "values file (JSON)")
	fs.BoolVar(&v.requireSource, "require-source", false, "use only values that have a source")
}

func (v *valueFlags) load() (macros.Values, error) {
	if v.values == "" {
		return nil, nil
	}
	return macros.LoadValues(v.values)
}

func cmdReport(args []string, out io.Writer) (int, error) {
	fs := flag.NewFlagSet("report", flag.ContinueOnError)
	var ff fileFlags
	var vf valueFlags
	ff.register(fs)
	vf.register(fs)
	format := fs.String("format", "table", "table, md or json")
	if err := parse(fs, args); err != nil {
		return 2, err
	}
	if fs.NArg() == 0 {
		return 2, errors.New("report: give a file or directory")
	}
	vals, err := vf.load()
	if err != nil {
		return 2, err
	}
	files, err := macros.ScanTree(fs.Args(), ff.walk())
	if err != nil {
		return 2, err
	}
	return printRows(out, macros.Summarize(macros.TreePlaces(files), vals, vf.requireSource), *format)
}

func printRows(out io.Writer, rows []macros.Row, format string) (int, error) {
	bad := 0
	for _, r := range rows {
		if r.Status != macros.StatusFilled && r.Status != macros.StatusDefault {
			bad++
		}
	}
	code := 0
	if bad > 0 {
		code = 1
	}
	switch format {
	case "json":
		return code, writeJSON(out, map[string]any{"macros": rows, "unresolved": bad})
	case "md":
		fmt.Fprintln(out, "| Macro | Status | Uses | Where | Source / needs |")
		fmt.Fprintln(out, "| --- | --- | --- | --- | --- |")
		for _, r := range rows {
			note := r.Source
			if r.Status == macros.StatusNeedsOwner || r.Status == macros.StatusUnknown {
				note = r.Needs
			}
			fmt.Fprintf(out, "| `%s` | %s | %d | %s | %s |\n", r.Name, r.Status, r.Count, strings.Join(r.Places, "<br>"), strings.ReplaceAll(note, "|", "/"))
		}
	default:
		for _, r := range rows {
			fmt.Fprintf(out, "%-28s %-12s %3d  %s\n", r.Name, r.Status, r.Count, strings.Join(r.Places, " "))
		}
	}
	return code, nil
}

func cmdFill(args []string, out io.Writer) (int, error) {
	fs := flag.NewFlagSet("fill", flag.ContinueOnError)
	var ff fileFlags
	var vf valueFlags
	ff.register(fs)
	vf.register(fs)
	noDefaults := fs.Bool("no-defaults", false, "ignore |default parts")
	final := fs.Bool("final", false, "turn \\[[ into [[ and fail when a macro is left (the last pass)")
	write := fs.Bool("write", false, "write the files in place")
	outDir := fs.String("out", "", "write the changed files under this directory instead")
	if err := parse(fs, args); err != nil {
		return 2, err
	}
	if fs.NArg() == 0 || vf.values == "" {
		return 2, errors.New("fill: give -values and a file or directory")
	}
	if *write && *outDir != "" {
		return 2, errors.New("fill: -write and -out are exclusive")
	}
	vals, err := vf.load()
	if err != nil {
		return 2, err
	}
	usable, unsourced := vals.Usable(vf.requireSource)
	for _, n := range unsourced {
		fmt.Fprintf(out, "skip %s: value has no source\n", n)
	}
	files, err := macros.ScanTree(fs.Args(), ff.walk())
	if err != nil {
		return 2, err
	}
	results, err := macros.FillTree(files, macros.Options{Values: usable, NoDefaults: *noDefaults, Final: *final})
	if err != nil {
		return 2, err
	}
	var filled, defaulted, unfilled int
	for _, r := range results {
		filled += len(r.Filled)
		defaulted += len(r.Defaulted)
		unfilled += len(r.Unfilled)
		for _, u := range r.Unfilled {
			fmt.Fprintf(out, "unfilled %s:%d %s\n", r.Path, u.Line, u.Raw)
		}
	}
	mode := "dry run"
	if *final && unfilled > 0 {
		fmt.Fprintf(out, "final: %d macro(s) left, nothing written\n", unfilled)
		return 1, nil
	}
	if *write || *outDir != "" {
		written, err := macros.WriteResults(results, *outDir)
		if err != nil {
			return 2, err
		}
		mode = fmt.Sprintf("%d file(s) written", len(written))
	}
	fmt.Fprintf(out, "filled %d, defaulted %d, unfilled %d (%s)\n", filled, defaulted, unfilled, mode)
	if unfilled > 0 {
		return 1, nil
	}
	return 0, nil
}

func cmdCheck(args []string, out io.Writer) (int, error) {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	var ff fileFlags
	var vf valueFlags
	ff.register(fs)
	vf.register(fs)
	if err := parse(fs, args); err != nil {
		return 2, err
	}
	if fs.NArg() == 0 {
		return 2, errors.New("check: give a file or directory")
	}
	vals, err := vf.load()
	if err != nil {
		return 2, err
	}
	files, err := macros.ScanTree(fs.Args(), ff.walk())
	if err != nil {
		return 2, err
	}
	usable, _ := vals.Usable(vf.requireSource)
	bad := 0
	for _, f := range files {
		for _, o := range f.Occurrences {
			if o.Escaped {
				continue
			}
			if _, ok := usable[o.Name]; ok || (o.HasDefault && vf.values != "") {
				continue
			}
			bad++
			fmt.Fprintf(out, "%s:%d %s\n", f.Path, o.Line, o.Raw)
		}
	}
	if bad > 0 {
		fmt.Fprintf(out, "%d macro(s) without a value\n", bad)
		return 1, nil
	}
	fmt.Fprintln(out, "no unresolved macros")
	return 0, nil
}

func cmdRemote(args []string, out io.Writer) (int, error) {
	if len(args) == 0 {
		return 2, errors.New("remote: list, report or fill")
	}
	sub := args[0]
	fs := flag.NewFlagSet("remote "+sub, flag.ContinueOnError)
	var vf valueFlags
	vf.register(fs)
	url := fs.String("url", "", "the site's MCP endpoint, e.g. https://site.example/mcp")
	tokenEnv := fs.String("token-env", "MCP_TOKEN", "environment variable that holds the bearer token")
	apply := fs.Bool("apply", false, "save the changes (fill is a dry run without it)")
	noDefaults := fs.Bool("no-defaults", false, "ignore |default parts")
	format := fs.String("format", "table", "table, md or json (report)")
	if err := parse(fs, args[1:]); err != nil {
		return 2, err
	}
	token := os.Getenv(*tokenEnv)
	if *url == "" || token == "" {
		return 2, fmt.Errorf("remote: give -url and a token in $%s", *tokenEnv)
	}
	c := &macros.HTTPCaller{URL: *url, Token: token}
	ctx := context.Background()
	fields, err := macros.ReadRemote(ctx, c)
	if err != nil {
		return 2, err
	}
	switch sub {
	case "list":
		for _, p := range macros.RemotePlaces(fields) {
			fmt.Fprintf(out, "%s:%d\t%s\n", p.Where, p.Occ.Line, p.Occ.Raw)
		}
		return 0, nil
	case "report":
		vals, err := vf.load()
		if err != nil {
			return 2, err
		}
		return printRows(out, macros.Summarize(macros.RemotePlaces(fields), vals, vf.requireSource), *format)
	case "fill":
		if vf.values == "" {
			return 2, errors.New("remote fill: give -values")
		}
		vals, err := vf.load()
		if err != nil {
			return 2, err
		}
		usable, _ := vals.Usable(vf.requireSource)
		changes, err := macros.FillRemote(ctx, c, fields, macros.Options{Values: usable, NoDefaults: *noDefaults}, !*apply)
		if err != nil {
			return 2, err
		}
		left := 0
		for _, ch := range changes {
			state := "unchanged"
			switch {
			case ch.ReadOnly && ch.Changed:
				state = "read only (edit in the site's code)"
			case ch.Changed:
				state = "would change"
				if *apply {
					state = "saved"
				}
			}
			fmt.Fprintf(out, "%s: %s (filled %d, defaulted %d, unfilled %d)\n", ch.Where(), state, len(ch.Filled), len(ch.Defaulted), len(ch.Unfilled))
			left += len(ch.Unfilled)
		}
		if left > 0 {
			return 1, nil
		}
		return 0, nil
	}
	return 2, fmt.Errorf("remote: unknown command %q", sub)
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
