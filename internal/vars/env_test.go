package vars

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func newEnv(t *testing.T, options ...Option) EnvMap {
	t.Helper()
	em, err := NewEnv(options...)
	if err != nil {
		t.Fatal(err)
	}
	return em
}

// Lowest first: public file, private file, -V. Merged per variable: the private file's `dev`
// adds to the public one's.
func TestNewEnvOrder(t *testing.T) {
	dir := t.TempDir()
	pub := write(t, dir, "pub.json", `{"dev": {"a": "pubfile", "b": "pubfile", "c": "pubfile", "n": 1.50}}`)
	priv := write(t, dir, "priv.json", `{"dev": {"b": "privfile", "c": "privfile"}}`)
	em := newEnv(t, WithFile(pub, false), WithFile(priv, false), WithVars(EnvVariables{"c": []byte(`"cliV"`)}))
	for name, want := range map[string]string{"a": `"pubfile"`, "b": `"privfile"`, "c": `"cliV"`, "n": `1.50`} {
		if got := string(em["dev"][name]); got != want {
			t.Errorf("%s = %s, want %s", name, got, want)
		}
	}
}

// -V reaches every environment, including one only the private file has.
func TestWithVarsEveryEnvironment(t *testing.T) {
	dir := t.TempDir()
	pub := write(t, dir, "pub.json", `{"dev": {}}`)
	priv := write(t, dir, "priv.json", `{"local": {"b": "priv"}}`)
	em := newEnv(t, WithFile(pub, false), WithFile(priv, false), WithVars(EnvVariables{"h": []byte(`"cli"`)}))
	if string(em["dev"]["h"]) != `"cli"` || string(em["local"]["h"]) != `"cli"` || string(em["local"]["b"]) != `"priv"` {
		t.Errorf("em = %v", em)
	}
}

// An optional file (looked for, not given) that isn't there is skipped; one that's there is read.
func TestWithFileOptional(t *testing.T) {
	dir := t.TempDir()
	priv := write(t, dir, PrivateFileName, `{"dev": {"b": "priv"}}`)
	em := newEnv(t, WithFile(filepath.Join(dir, PublicFileName), true), WithFile(priv, true))
	if string(em["dev"]["b"]) != `"priv"` {
		t.Errorf("em = %v", em)
	}
}

func TestWithFileErrors(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct {
		name, content, want string
	}{
		{"strict JSON", "{\"dev\": {\n  \"a\": 1,\n}}", ": invalid character '}' looking for beginning of object key string"},
		{"text after the object", `{"dev": {}} {"prod": {}}`, ": invalid character '{' after top-level value"},
		{"null environment", `{"prod": {}, "dev": null}`, `: environment "dev" must be a JSON object`},
		{"environment not an object", `{"dev": [1]}`, ": json: cannot unmarshal array"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := write(t, dir, strings.ReplaceAll(c.name, " ", "-")+".json", c.content)
			_, err := NewEnv(WithFile(p, false))
			if err == nil || !strings.Contains(err.Error(), p+c.want) {
				t.Errorf("err = %v, want %q", err, p+c.want)
			}
		})
	}
	t.Run("given file missing", func(t *testing.T) {
		_, err := NewEnv(WithFile(filepath.Join(dir, "typo.json"), false))
		if err == nil || !strings.Contains(err.Error(), "typo.json: no such file") {
			t.Errorf("err = %v", err)
		}
	})
	// optional skips only a missing file: one that's found and broken is still an error.
	t.Run("optional file broken", func(t *testing.T) {
		p := write(t, t.TempDir(), PublicFileName, `{"dev": {"a": 1,}}`)
		_, err := NewEnv(WithFile(p, true))
		if err == nil || !strings.Contains(err.Error(), p+": invalid character") {
			t.Errorf("err = %v", err)
		}
	})
	// ...and so is one that's there but can't be read.
	t.Run("optional path is a directory", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), PublicFileName)
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := NewEnv(WithFile(p, true)); err == nil || !strings.Contains(err.Error(), "is a directory") {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("empty path", func(t *testing.T) {
		if _, err := NewEnv(WithFile("", true)); err == nil {
			t.Error("want an error")
		}
	})
}

func TestUseEnv(t *testing.T) {
	em := EnvMap{"dev": {"a": []byte(`1`)}, "prod": {}}
	env, err := UseEnv(em, "dev")
	if err != nil || string(env["a"]) != `1` {
		t.Errorf("env = %v, err = %v", env, err)
	}
	if _, err := UseEnv(em, "nope"); err == nil || !strings.HasPrefix(err.Error(), "no environment named nope") {
		t.Errorf("err = %v", err)
	}
}
