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
