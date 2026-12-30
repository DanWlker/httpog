# TODO

Open decisions, to settle before the code that needs them.

## `run/`

1. **`import` and `run` rules.** From ijhttp runs (research/ijhttp-grammar.md items 37 and 40):
   - `import other.http` on its own runs nothing; it only makes `other.http`'s requests available to `run`.
   - `run #t` runs `t` with its own pre-request scripts and handlers, and with the `=` common scripts of `t`'s file, not the caller's.
   - `run #t` for a request in the same file fails in ijhttp.
   Record these as httpog's rules, or differ?
2. **`run` overrides in the target's pre-request scripts.** In ijhttp, `run #t (@a=x)` reaches `t`'s URL, but `request.variables.get("a")` is `undefined` in `t`'s pre-request script (IJPL-231562). Proposal: make overrides visible there.

## `syntax/`: body kinds (revisit)

3. **Form-urlencoded bodies.** Remove every newline (ijhttp) or only those around `&` (kulala). Either way, keep repeated keys: kulala collapses `a=1&a=2` to `a=2`.
4. **Multipart bodies.** Keep the user's boundary (kulala) or replace it with a random one (ijhttp). Either way: read `boundary=` from `Content-Type`, including the quoted form; send CRLF line endings; the line break before each `--boundary` isn't part content (RFC 2046 §5.1.1); if the user's boundary is kept, check it doesn't occur inside a part (for example in an inserted `< file`). Comment lines in parts are sent (no comments in bodies, decided).
   Before deciding: run the same form and multipart files through ijhttp and kulala-core and compare what each sends.

## `syntax/` and tree-sitter-http: clearer messages for wrong-form lines

Both lines are errors today and stay errors; only the message changes. Do them together. The fix belongs in the grammar: give each line a node of its own and let the reader report it, rather than have the reader guess from a syntax error's text.

5. **`= ./lib.js`** (a common script from a file). Today: `syntax error: "= ./lib.js"`. Spec, docs and ijhttp's CLI don't support the form (research/ijhttp-grammar.md item 34). Proposal: the grammar reads `= path` as a `common_script` with a `path` field, like `< ./pre.js`, and the reader says `a common script can't come from a file; write ={% import … from './lib.js' %}`.
6. **`import` or `=` out of order** (for example `@a = 1` then `import other.http`). Today, since tree-sitter-http decision 5 (2026-12-30), the line reads as a request to the URL `import`: `"import other.http" is not a valid request line: a URL can't contain spaces`. Proposal: the grammar reads a misplaced `import` or `=` line as what it is, and the reader says `import must come before any @variable, = script or request` (and the same for `=`). This moves the ordering rule from the grammar (decision 2 there; STRUCTURE.md reader decision 7) to the reader, and changes the corpus tests for those cases. Not prototyped: check for new conflicts.
