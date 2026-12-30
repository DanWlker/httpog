// Package syntax turns .http text into plain Go values. Nothing is executed and no variable is
// resolved: values that may hold {{variables}} stay as Templates.
package syntax

// Pos is a 1-based line and column. Columns count bytes.
type Pos struct {
	Line int
	Col  int
}

// VarDeclaration is `@name = value`: an `@var` line or a `run` override. Escapes in the value
// (`\n`, `\uXXXX`, …) are already decoded in both.
type VarDeclaration struct {
	Pos   Pos
	Name  string
	Value Template
}

// Document is one .http file.
type Document struct {
	Path          string
	Imports       []Import
	CommonScripts []InlineScript   // `= {% %}`, in file order; they share one JavaScript scope
	Vars          []VarDeclaration // `@name = value` from every section: file scope
	Sections      []Section
}

// Section is the text up to the next `###`. Each is read on its own, like a separate file.
type Section struct {
	Pos     Pos
	Name    string // after `###`, trimmed; empty when there is none
	Runs    []Run
	Request *Request // nil for a section without one (only variables or `run` lines, say)
}

type Import struct {
	Pos  Pos
	Path string
}

// Run is `run #name (@a=1)` or `run ./file.http`.
type Run struct {
	Pos       Pos
	Target    string
	Overrides []VarDeclaration
}

type Request struct {
	Pos        Pos
	Directives []Directive // the `# @…` lines above the request line, in order
	PreScripts []Script    // `< {% %}` / `< file.js`, in order
	Method     string      // GET when the file gives none
	URL        Template    // continuation lines already joined
	Version    string      // as written, e.g. `HTTP/2 (Prior Knowledge)`; empty when absent. run/ checks it
	Headers    []Header
	Body       Body // nil when there is none
	Handlers   []Script
	Outputs    []Output
}

// Directive is `# @name value`. Which names exist, and what they do, is for the runner.
type Directive struct {
	Pos   Pos
	Name  string
	Value string // trimmed; empty for `# @no-redirect`
}

type Header struct {
	Pos   Pos
	Name  string
	Value Template
}

// Output is `>> path` or, with Overwrite, `>>! path`.
type Output struct {
	Pos       Pos
	Path      Template
	Overwrite bool
}

// Script is an InlineScript or a FileScript.
type Script interface{ isScript() }

// InlineScript is the code between `{%` and `%}`.
type InlineScript struct {
	Pos  Pos
	Code string
}

// FileScript is `< file.js` or `> file.js`.
type FileScript struct {
	Pos  Pos
	Path string
}

func (InlineScript) isScript() {}
func (FileScript) isScript()   {}

// Template is text with {{variables}} left in place.
type Template []Part

// Part is Text or Var.
type Part interface{ isPart() }

type Text string

// Var is `{{Name}}`. Name is the text between the braces, as written.
type Var struct {
	Pos  Pos
	Name string
}

func (Text) isPart() {}
func (Var) isPart()  {}

// Body is the request body: Text and Var parts, `< file` inputs and, in WEBSOCKET requests,
// `===` message separators. Trailing blank lines are dropped (see body() in parse.go).
type Body []BodyPart

// BodyPart is Text, Var, InputFile or MessageSeparator.
type BodyPart interface{ isBodyPart() }

// InputFile is a `< ./file` line inside a body.
type InputFile struct {
	Pos  Pos
	Path string
}

// MessageSeparator is a `===` line in a WEBSOCKET body.
type MessageSeparator struct {
	Pos    Pos
	Action SeparatorAction
}

// SeparatorAction is what a `===` line does before the next message.
type SeparatorAction int

const (
	Send          SeparatorAction = iota // `===`: send the next message straight away
	WaitForServer                        // `=== wait-for-server`: wait for one server message first
)

func (a SeparatorAction) String() string {
	if a == WaitForServer {
		return "wait-for-server"
	}
	return "send"
}

func (a SeparatorAction) MarshalText() ([]byte, error) { return []byte(a.String()), nil }

func (Text) isBodyPart()             {}
func (Var) isBodyPart()              {}
func (InputFile) isBodyPart()        {}
func (MessageSeparator) isBodyPart() {}

// Severity of a Diagnostic. A file with any Error must not run.
type Severity int

const (
	Error Severity = iota
	Warning
)

type Diagnostic struct {
	Pos      Pos
	Severity Severity
	Message  string
}

func (s Severity) String() string {
	if s == Warning {
		return "warning"
	}
	return "error"
}

func (s Severity) MarshalText() ([]byte, error) { return []byte(s.String()), nil }
