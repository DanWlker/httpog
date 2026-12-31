package syntax

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	tshttp "github.com/DanWlker/tree-sitter-http/bindings/go"
	ts "github.com/tree-sitter/go-tree-sitter"
)

var language = ts.NewLanguage(tshttp.Language())

// ijhttp sends every line break as \n, whether the file has \r\n, \r or \n (run 2026-12-24), so
// they're all made \n first and nothing after this sees a \r line ending.
var lineEndings = strings.NewReplacer("\r\n", "\n", "\r", "\n")

// Parse reads one .http file. The Document holds everything that parsed, even when there are
// diagnostics; a file with any Error diagnostic must not run.
func Parse(src []byte, path string) (*Document, []Diagnostic) {
	// A copy: the caller's src is never written to.
	src = []byte(lineEndings.Replace(string(src)))
	// The grammar needs every line, the last included, to end in a newline.
	if len(src) > 0 && src[len(src)-1] != '\n' {
		src = append(src, '\n')
	}
	parser := ts.NewParser()
	defer parser.Close()
	if err := parser.SetLanguage(language); err != nil {
		panic(err) // the grammar and go-tree-sitter disagree on the ABI: a build problem
	}
	tree := parser.Parse(src, nil)
	defer tree.Close()

	r := reader{src: src, doc: &Document{Path: path}}
	r.syntaxErrors(tree.RootNode())
	// When nothing parses, the root itself is an ERROR node, already reported: there's no
	// document to read.
	if !isBroken(tree.RootNode()) {
		r.document(tree.RootNode())
	}
	slices.SortStableFunc(r.diags, func(a, b Diagnostic) int {
		return cmp.Or(cmp.Compare(a.Pos.Line, b.Pos.Line), cmp.Compare(a.Pos.Col, b.Pos.Col))
	})
	return r.doc, r.diags
}

type reader struct {
	src   []byte
	doc   *Document
	diags []Diagnostic
}

func (r *reader) report(n *ts.Node, sev Severity, format string, args ...any) {
	r.diags = append(r.diags, Diagnostic{Pos: pos(n), Severity: sev, Message: fmt.Sprintf(format, args...)})
}

func pos(n *ts.Node) Pos {
	p := n.StartPosition()
	return Pos{Line: int(p.Row) + 1, Col: int(p.Column) + 1}
}

func (r *reader) text(n *ts.Node) string { return n.Utf8Text(r.src) }

func (r *reader) field(n *ts.Node, name string) string {
	if c := n.ChildByFieldName(name); c != nil {
		return r.text(c)
	}
	return ""
}

// syntaxErrors reports every ERROR and MISSING node in the tree, wherever it sits, so the
// walk below can skip them without missing one.
func (r *reader) syntaxErrors(n *ts.Node) {
	switch {
	case n.IsError():
		r.report(n, Error, "syntax error: %q", r.firstLine(n))
	case n.IsMissing():
		r.report(n, Error, "syntax error: missing %q", n.Kind())
	case n.HasError():
		before := len(r.diags)
		for i := range n.ChildCount() {
			r.syntaxErrors(n.Child(i))
		}
		// The error is in a hidden token (a missing newline, say), which the node API never
		// shows: report it at n.
		if len(r.diags) == before {
			r.report(n, Error, "syntax error: %q", r.firstLine(n))
		}
	}
}

func (r *reader) firstLine(n *ts.Node) string {
	line, _, _ := strings.Cut(strings.TrimLeft(r.text(n), " \t\f\n"), "\n")
	return line
}

func isBroken(n *ts.Node) bool { return n.IsError() || n.IsMissing() }

// children returns n's children, without the syntax errors (syntaxErrors reported them).
func (r *reader) children(n *ts.Node) []ts.Node {
	var out []ts.Node
	cur := n.Walk()
	defer cur.Close()
	for _, c := range n.Children(cur) {
		if !isBroken(&c) {
			out = append(out, c)
		}
	}
	return out
}

// reportUnexpectedIfNamed reports a named node the reader doesn't know in this place. The grammar never
// produces one; seeing it means the grammar changed and the reader wasn't updated.
func (r *reader) reportUnexpectedIfNamed(n, c *ts.Node) {
	if c.IsNamed() && c.Kind() != "comment" {
		r.report(c, Error, "internal error: unexpected %s in %s; please report this", c.Kind(), n.Kind())
	}
}

func (r *reader) document(root *ts.Node) {
	for _, c := range r.children(root) {
		switch c.Kind() {
		case "import":
			r.doc.Imports = append(r.doc.Imports, Import{Pos: pos(&c), Path: strings.TrimSpace(r.field(&c, "path"))})
		case "common_script":
			if s, ok := r.script(&c).(InlineScript); ok {
				r.doc.CommonScripts = append(r.doc.CommonScripts, s)
			}
		case "section":
			r.section(&c)
		default:
			r.reportUnexpectedIfNamed(root, &c)
		}
	}
}

func (r *reader) section(n *ts.Node) {
	s := Section{Pos: pos(n)}
	var directives []Directive
	var pre []Script
	var loose []*ts.Node // directives and pre-request scripts, in case there is no request
	unclosed := false    // an unclosed `< {%` is already an error; don't also warn
	for _, c := range r.children(n) {
		switch c.Kind() {
		case "separator":
			s.Name = strings.TrimSpace(r.field(&c, "name"))
		case "directive":
			directives = append(directives, Directive{
				Pos:   pos(&c),
				Name:  r.field(&c, "name"),
				Value: strings.TrimSpace(r.field(&c, "value")),
			})
			loose = append(loose, &c)
		case "file_variable":
			r.doc.Vars = append(r.doc.Vars, r.varDeclaration(&c))
		case "run":
			s.Runs = append(s.Runs, r.run(&c))
		case "pre_request_script":
			if sc := r.script(&c); sc != nil {
				pre = append(pre, sc)
				loose = append(loose, &c)
			} else {
				unclosed = true
			}
		case "request":
			s.Request = r.request(&c)
			s.Request.Directives = directives
			s.Request.PreScripts = pre
		default:
			r.reportUnexpectedIfNamed(n, &c)
		}
	}
	if s.Request == nil && !unclosed {
		for _, c := range loose {
			what := "directive"
			if c.Kind() == "pre_request_script" {
				what = "pre-request script"
			}
			r.report(c, Warning, "%s applies to nothing: no request follows it before the next ###", what)
		}
	}
	r.doc.Sections = append(r.doc.Sections, s)
}

func (r *reader) run(n *ts.Node) Run {
	run := Run{Pos: pos(n), Target: strings.TrimSpace(r.field(n, "target"))}
	for _, c := range r.children(n) {
		switch c.Kind() {
		case "run_override":
			run.Overrides = append(run.Overrides, r.varDeclaration(&c))
		case "run_target":
		default:
			r.reportUnexpectedIfNamed(n, &c)
		}
	}
	return run
}

// varDeclaration reads `@name = value`, an `@var` line or a `run` override, the same way.
func (r *reader) varDeclaration(n *ts.Node) VarDeclaration {
	return VarDeclaration{
		Pos:   pos(n),
		Name:  r.field(n, "name"),
		Value: r.unescape(r.template(n.ChildByFieldName("value")), pos(n)),
	}
}

// script reads the script or path of a `<`, `>` or `=` line. It reports an unclosed script
// and returns nil for it.
func (r *reader) script(n *ts.Node) Script {
	if p := n.ChildByFieldName("path"); p != nil {
		return FileScript{Pos: pos(n), Path: strings.TrimSpace(r.text(p))}
	}
	for _, c := range r.children(n) {
		switch c.Kind() {
		case "script":
			return InlineScript{Pos: pos(&c), Code: r.field(&c, "body")}
		case "unclosed_script":
			r.report(&c, Error, "script not closed: no %%} before the next ### or the end of the file")
		default:
			r.reportUnexpectedIfNamed(n, &c)
		}
	}
	return nil
}

func (r *reader) request(n *ts.Node) *Request {
	req := &Request{Pos: pos(n), Method: "GET"}
	// By index, not children(), because FieldNameForChild needs the index. The field name is the
	// child's role in the request (`url:`, `handler:`); its kind only says what it looks like,
	// and a kind isn't promised to fill just one field.
	for i := range n.ChildCount() {
		c := n.Child(i)
		if isBroken(c) {
			continue
		}
		switch n.FieldNameForChild(uint32(i)) {
		case "method":
			req.Method = strings.TrimSpace(r.text(c))
		case "url":
			req.URL = joinURL(r.template(c))
		case "version":
			req.Version = r.text(c)
		case "header":
			req.Headers = append(req.Headers, Header{
				Pos:   pos(c),
				Name:  r.field(c, "name"),
				Value: trimTemplate(r.template(c.ChildByFieldName("value"))),
			})
		case "body":
			req.Body = r.body(c)
		case "handler":
			if sc := r.script(c); sc != nil {
				req.Handlers = append(req.Handlers, sc)
			}
		case "output":
			req.Outputs = append(req.Outputs, Output{
				Pos:       pos(c),
				Path:      trimTemplate(r.template(c.ChildByFieldName("path"))),
				Overwrite: c.Child(0).Kind() == ">>!",
			})
		default:
			if c.Kind() != "unexpected_text" {
				r.reportUnexpectedIfNamed(n, c)
				break
			}
			// The line isn't always meant as a request (a misplaced `import x` reads as the URL
			// `import`), so the message quotes the request line, all its lines if the URL
			// continues, rather than calling a part of it the URL.
			line := strings.TrimSpace(string(r.src[n.StartByte():c.EndByte()]))
			r.report(c, Error, "%q is not a valid request line: a URL can't contain spaces", line)
		}
	}
	return req
}

// variable reads `{{name}}`, trimmed: `{{ a }}` is `{{a}}`, as in ijhttp. An empty one, `{{}}`
// or `{{ }}`, is an error (decided 2026-12-24): it can never resolve, and is almost always a
// typo. ijhttp sends it as written.
func (r *reader) variable(n *ts.Node) Var {
	v := Var{Pos: pos(n), Name: strings.TrimSpace(r.field(n, "name"))}
	if v.Name == "" {
		r.report(n, Error, "empty variable %q: write a name between the braces", r.text(n))
	}
	return v
}

// template reads a node whose text may hold {{variables}}: the text between variables becomes
// Text parts. A nil node (an empty value) gives an empty Template.
func (r *reader) template(n *ts.Node) Template {
	if n == nil {
		return nil
	}
	var t Template
	at := n.StartByte()
	for _, c := range r.children(n) {
		if c.Kind() != "variable" {
			r.reportUnexpectedIfNamed(n, &c) // Note: normal text will not get reported as they are not named
			continue
		}
		if c.StartByte() > at {
			t = append(t, Text(r.src[at:c.StartByte()]))
		}
		t = append(t, r.variable(&c))
		at = c.EndByte()
	}
	if n.EndByte() > at {
		t = append(t, Text(r.src[at:n.EndByte()]))
	}
	return t
}

// trimTemplate trims spaces from the start of the first part and the end of the last, when
// those are Text. It writes into t, so pass only a template the caller owns. A template that
// trims to nothing is nil, like a value that was never written (`X:`).
func trimTemplate(t Template) Template {
	if len(t) > 0 {
		if s, ok := t[0].(Text); ok {
			if s = Text(strings.TrimLeft(string(s), " \t\f")); s == "" {
				t = t[1:]
			} else {
				t[0] = s
			}
		}
	}
	if len(t) > 0 {
		if s, ok := t[len(t)-1].(Text); ok {
			if s = Text(strings.TrimRight(string(s), " \t\f")); s == "" {
				t = t[:len(t)-1]
			} else {
				t[len(t)-1] = s
			}
		}
	}
	if len(t) == 0 {
		return nil
	}
	return t
}

var urlBreak = regexp.MustCompile(`[ \t\f]*\n[ \t\f]*`)

// joinURL joins continuation lines with nothing between them, each trimmed (spec §3.2.1).
func joinURL(t Template) Template {
	for i, p := range t {
		if s, ok := p.(Text); ok {
			t[i] = Text(urlBreak.ReplaceAllString(string(s), ""))
		}
	}
	// `{{a}}` then `  {{b}}` on the next line leaves an empty Text between the two.
	return trimTemplate(slices.DeleteFunc(t, func(p Part) bool { return p == Text("") }))
}

func (r *reader) body(n *ts.Node) Body {
	var b Body
	at := n.StartByte()
	text := func(end uint) {
		if end > at {
			b = append(b, Text(r.src[at:end]))
		}
	}
	// Text that ends at a `<` line, a `===` line or the end of the body loses its trailing blank
	// lines and its last line break, and keeps everything else, as in ijhttp: `\t}  ` then
	// blank lines sends `\t}  `. The spec (§4.2.2) says whitespace around the body is trimmed,
	// but its only example is blank lines, and ijhttp keeps indents and trailing spaces.
	textBeforeLine := func(end uint) {
		s := string(r.src[at:end])
		last := strings.LastIndexFunc(s, func(c rune) bool { return !strings.ContainsRune(" \t\f\n", c) })
		if last < 0 && (at == n.StartByte() || r.src[at-1] == '\n') {
			s = "" // only blank lines
		} else if i := strings.IndexByte(s[last+1:], '\n'); i >= 0 {
			s = s[:last+1+i] // spaces after a {{variable}} are kept, like any line's
		}
		if s != "" {
			b = append(b, Text(s))
		}
	}
	for _, c := range r.children(n) {
		switch c.Kind() {
		case "variable":
			text(c.StartByte())
			b = append(b, r.variable(&c))
		case "input_file":
			textBeforeLine(c.StartByte())
			b = append(b, InputFile{Pos: pos(&c), Path: strings.TrimSpace(r.field(&c, "path"))})
		case "message_separator":
			textBeforeLine(c.StartByte())
			// Checked here, not in run/: the actions are a fixed part of the file format, like
			// escapes, not something that depends on what the client supports.
			sep := MessageSeparator{Pos: pos(&c)}
			switch action := strings.TrimSpace(r.field(&c, "action")); action {
			case "":
			case "wait-for-server":
				sep.Action = WaitForServer
			default:
				r.report(&c, Error, "unknown === action %q: the only one is wait-for-server", action)
			}
			b = append(b, sep)
		default:
			r.reportUnexpectedIfNamed(n, &c)
			continue
		}
		at = c.EndByte()
	}
	textBeforeLine(n.EndByte())
	return b
}

// unescape decodes `\n`, `\r`, `\t`, `\\` and `\uXXXX` in the Text parts of a value, and reports
// any other escape. ijhttp does this for `@var` values only (silently running nothing for a bad
// escape, and for `\u0080`–`\u00ff`); httpog also does it for `run` overrides, which ijhttp
// takes as written.
func (r *reader) unescape(t Template, at Pos) Template {
	t = trimTemplate(t)
	for i, p := range t {
		s, ok := p.(Text)
		if !ok || !strings.Contains(string(s), `\`) {
			continue
		}
		var out strings.Builder
		rest := string(s)
		for {
			before, after, found := strings.Cut(rest, `\`)
			out.WriteString(before)
			if !found {
				break
			}
			if after == "" {
				// `\` right before a {{variable}}, or at the end of the value
				r.diags = append(r.diags, Diagnostic{
					Pos: at, Severity: Error,
					Message: `unsupported escape "\" at the end of the text: use \\ for a backslash`,
				})
				break
			}
			switch after[0] {
			case 'n':
				out.WriteByte('\n')
			case 'r':
				out.WriteByte('\r')
			case 't':
				out.WriteByte('\t')
			case '\\':
				out.WriteByte('\\')
			case 'u':
				code, err := strconv.ParseUint(after[1:min(5, len(after))], 16, 32)
				if err != nil || len(after) < 5 {
					r.diags = append(r.diags, Diagnostic{
						Pos: at, Severity: Error,
						Message: fmt.Sprintf(`bad escape "\%s": \u needs 4 hex digits`, after[:min(5, len(after))]),
					})
					rest = after[1:]
					continue
				}
				ch, n := rune(code), 5
				if utf16.IsSurrogate(ch) {
					// Characters past U+FFFF, such as emoji, are written as a pair: \uD83D\uDE00.
					low := after[5:]
					if len(low) >= 6 && low[:2] == `\u` {
						lc, err := strconv.ParseUint(low[2:6], 16, 32)
						if d := utf16.DecodeRune(ch, rune(lc)); err == nil && d != utf8.RuneError {
							ch, n = d, 11
						}
					}
					if n == 5 {
						r.diags = append(r.diags, Diagnostic{
							Pos: at, Severity: Error,
							Message: fmt.Sprintf(`bad escape "\%s": a surrogate needs its pair, as in \uD83D\uDE00`, after[:5]),
						})
					}
				}
				out.WriteRune(ch)
				rest = after[n:]
				continue
			default:
				ch, size := utf8.DecodeRuneInString(after)
				r.diags = append(r.diags, Diagnostic{
					Pos: at, Severity: Error,
					Message: fmt.Sprintf(`unsupported escape "\%c": only \n, \r, \t, \\ and \uXXXX are allowed`, ch),
				})
				out.WriteRune(ch)
				rest = after[size:]
				continue
			}
			rest = after[1:]
		}
		t[i] = Text(out.String())
	}
	return t
}
