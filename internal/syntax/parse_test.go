package syntax

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	ts "github.com/tree-sitter/go-tree-sitter"
)

var update = flag.Bool("update", false, "rewrite the .golden.json files")

// Each testdata/*.http is parsed and compared, as JSON, with its .golden.json.
// Run `go test ./internal/syntax -update` after a deliberate change, and review the diff.
func TestGolden(t *testing.T) {
	files, err := filepath.Glob("testdata/*.http")
	if err != nil || len(files) == 0 {
		t.Fatalf("no test files: %v", err)
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			doc, diags := Parse(src, filepath.Base(f))
			got, err := json.MarshalIndent(struct {
				Document    *Document
				Diagnostics []Diagnostic
			}{doc, diags}, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, '\n')
			golden := strings.TrimSuffix(f, ".http") + ".golden.json"
			if *update {
				if err := os.WriteFile(golden, got, 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("%v (run with -update to create it)", err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("%s differs from the parse; run with -update and diff:\n%s", golden, got)
			}
		})
	}
}

// Parse must never panic, whatever the tree-sitter tree looks like after error recovery. It must
// also report an error for every broken tree, and never meet a node it doesn't know.
func FuzzParse(f *testing.F) {
	files, _ := filepath.Glob("testdata/*.http")
	for _, name := range files {
		src, _ := os.ReadFile(name)
		f.Add(src)
	}
	f.Fuzz(func(t *testing.T, src []byte) {
		doc, diags := Parse(src, "fuzz.http")
		hasError := false
		for _, d := range diags {
			hasError = hasError || d.Severity == Error
			if strings.HasPrefix(d.Message, "internal error") {
				t.Fatalf("%s: %s", d.Message, src)
			}
		}

		// trimTemplate trims no newline: it relies on single-line values never holding one.
		// Error recovery can stretch a value over lines, so only error-free files are checked.
		for _, sec := range doc.Sections {
			if hasError || sec.Request == nil {
				continue
			}
			lines := []Template{sec.Request.URL}
			for _, h := range sec.Request.Headers {
				lines = append(lines, h.Value)
			}
			for _, o := range sec.Request.Outputs {
				lines = append(lines, o.Path)
			}
			for _, l := range lines {
				for _, part := range l {
					if s, ok := part.(Text); ok && strings.Contains(string(s), "\n") {
						t.Fatalf("newline in single-line value %q: %q", s, src)
					}
				}
			}
		}

		// The same tree Parse saw, built separately.
		text := []byte(lineEndings.Replace(string(src)))
		if len(text) > 0 && text[len(text)-1] != '\n' {
			text = append(text, '\n')
		}
		p := ts.NewParser()
		defer p.Close()
		if err := p.SetLanguage(language); err != nil {
			t.Fatal(err)
		}
		tree := p.Parse(text, nil)
		defer tree.Close()
		if tree.RootNode().HasError() && !hasError {
			t.Fatalf("the tree has a syntax error but Parse reported none: %q", src)
		}
	})
}

// Parse adds a final newline when the file lacks one. It must not write it into the caller's
// memory: src here has spare capacity, and the byte after it is a sentinel that must survive.
func TestParseKeepsCallerBuffer(t *testing.T) {
	buf := []byte("GET http://h/xZ")
	src := buf[:len(buf)-1]
	Parse(src, "f.http")
	if buf[len(buf)-1] != 'Z' {
		t.Fatalf("Parse overwrote the caller's buffer: %q", buf)
	}
}
