# seqdiff

Edit scripts for any sequence, in pure Go (generic, Go 1.27). Where
`go-simd/levenshtein` returns a distance, seqdiff returns the script: a list of
`Equal`, `Insert`, `Delete` and `Substitute` operations with indices into both
inputs.

```go
s, err := seqdiff.Myers(a, b, func(x, y Glyph) bool { return x.Near(y, 0.01) }, nil)
for _, op := range s.Ops { fmt.Println(op.Kind, op.A, op.B) }
```

| Function | Algorithm | Result |
|---|---|---|
| `Myers` | Myers 1986 O(ND), linear-space middle snake (section 4b) | minimal insert/delete script, caller-supplied equality (tolerances allowed) |
| `Patience` | unique-key anchors (longest chain), Myers between anchors | fast on long sequences; not always minimal (`Script.Exact` says which) |
| `Align` | Needleman-Wunsch 1970 costs, Hirschberg 1975 linear space | minimal-cost global alignment with caller costs for substitution, insertion, deletion |
| `Verify`, `Apply` | | check a script against its inputs; replay it |

## Bounds

* `Options.MaxD` caps the edit distance explored by `Myers`/`Patience`. Past
  the cap the call returns `ErrLimit`, or with `Options.Degrade` replaces the
  unresolved range by delete-then-insert (valid, not minimal, `Exact == false`).
* `Options.MaxCells` caps the work of `Align` (`ErrLimit`).
* Inputs of 2^31-1 elements or more give `ErrTooLarge`; costs outside
  [0, 2^30] give `ErrCost`; totals are `int64`, so nothing wraps.
* Memory is O(N+M) for all three; `Patience` recursion depth is capped at 64.

## Verification

Tests assert, against brute-force dynamic programming: Myers cost equals
the LCS distance, `Align` equals `levenshtein.Distance` on strings and a
reference Needleman-Wunsch for weighted costs, and `Apply(script, a)` yields
`b` for every script. `FuzzMyers` runs all three algorithms; its corpus is
in `testdata/fuzz`. Statement coverage is 100 % and CI refuses less.

## Benchmarks

Run `go test -bench . -benchmem` (100 000 elements, ~1 % edits). Timings
against a reference diff tool are not yet recorded: the measuring machine was
at 1-minute load above 40 when this was written (rule: never measure above
~8). Reference tools: GNU diffutils `diff` and Go's `internal/diff` (not
importable; `x/tools/internal/diff/lcs` likewise). Until the table is filled
in, treat the performance claim as unmeasured.

## Why `go-deltasync`

The org already holds the diff and delta family (`rdiff`, `vcdiff`, `zsync2`,
`zchunk`, `bita`, `chunk`). `go-simd` is for SIMD kernels and `go-typeset` for
typesetting; neither fits a generic sequence algorithm. First consumer:
go-tex, for glyph, line and trace diffs of its PDFs against pdflatex's.

## References

E. W. Myers, "An O(ND) Difference Algorithm and Its Variations",
Algorithmica 1(2), 1986 (read). D. S. Hirschberg, CACM 18(6), 1975, and
S. B. Needleman, C. D. Wunsch, J. Mol. Biol. 48, 1970 (cited, not re-read).
