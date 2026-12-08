# Explicit-break output contract (WS-00)

`explicit-breaks.json` is reviewed **desired output**, not current engine output
or a supported replay format. It records the source-backed LF contract agreed
in `tytui/doc/WHITESPACE.md` on 2026-12-08. Khipu now implements source-backed LF controls and horizontal freezing;
TYPE-WS-01 now verifies assembly, fitting, bidi scopes and retained rendering.
Preserved-mode admission remains pending.

All ranges are half-open processed UTF-8 bytes. `source` is logical consumption;
`control` belongs to the line it closes and is separate from visible `ink`.
Terminal LF consumes its source once, without an additional EOF line. Empty
input has no assembled line. Leading/consecutive breaks make genuine blank
lines; the multibyte case distinguishes byte and scalar offsets.

The font-free model has five units per visible scalar, a ten-unit owner strut,
zero skips and no leading box or first-line minimum. `width` uses these abstract
units; the exact-width case must close only once. This is not a CSS/DU conversion
or a pinned-font metric snapshot. Continuation attempts explicitly give their
line height, including zero, independently of glyph ink. Separate runtime tests verify font metrics, source
style contributions and bidi resolution without rewriting these expectations.

Each continuation row is an independent attempt against its named case:
`before`/`after` count committed lines, `selected` is the proposed complete-line
count, and `commit: false` models rejection or cancellation before commitment.
`consumed` covers only this attempt; `remaining` starts after the committed
prefix. No-room, accepting the first line and then the blank, terminal
completion, rejection/cancellation and a valid zero-height blank are explicit.
A changed width leaves the accepted prefix untouched and the next blank pending;
these short suffixes fit either width. Cases requiring different soft wraps are
left to the later continuation runtime gate.

`TestExplicitBreakContractFixtures` and
`TestExplicitBreakContinuationFixtures` check the data's source partition and
acceptance ledger; they do **not** implement or test a simulated line breaker or
resume from byte offsets. `TestWhitespaceEmptyAndEOFBaseline` executes today's
pipeline for the already-supported empty/non-control cases with both breakers.
Khipu executes an unchanged copy of these fixtures through both breakers,
intrinsic measurement, freezing and exact checkpoints. Its `KTHardBreak` and
`FrozenLine.HardBreak` retain LF provenance independently of glyph coverage.
Non-LF unrepresentable separators still fail atomically.

`TestExplicitBreakFixtureAssembly` and `TestExplicitBreakFixtureFitting` now run
these unchanged targets against actual line heights, freezing and checkpoints
for both breakers. Separate tests check terminating-source metrics, sealed-service
refitting, callback release, bidi scope isolation, and real-font retained proofs.
Byte offsets remain observations, not continuation authority. Preserved-mode
admission, tabs and other separators remain separate gates. Tests never rewrite
this file.
