# Coverage Attribution — Full Path

Status: design document (2026-04-05)

This document describes the full attribution path from "aggregate coverage
number" to "which test covers which line of which file." Each level builds
on the previous one. Every level has three surfaces: CLI, web, and diff.
Scripttest attribution threads through all of them.

## The six levels of attribution

```
Level  Question                               CLI            Web              Diff
─────  ──────────────────────────────────────  ─────────────  ───────────────  ──────────────────
  1    What % of my code is covered?           covtree pct    Coverage tab     covdiff summary
  2    Which functions are covered?             covtree func   expand package   covdiff func
  3    Which script command covered what?       covtree attr   Scripts tab      covdiff --scripts
  4    How many times was each line hit?        covtree count  hover/gutter     covdiff --counts
  5    What does the covered source look like?  covtree src    inline source    covdiff src
  6    Which test covers which line?            covpertest     source overlay   covdiff --per-test
```

## Three surfaces

Every attribution level should be usable in three ways:

**CLI (covtree, covdiff)** — terminal output, scriptable, CI-friendly.
The primary interface for developers who live in the terminal. Must produce
greppable, diff-friendly output. No browser required.

**Web (covtree-web)** — interactive exploration. Good for deep dives and
sharing. Builds on the CLI data model — the web viewer never has data the
CLI can't produce.

**Diff** — comparing two coverage snapshots at any attribution level.
"What changed?" is the question developers ask most. Every level should
answer it for both absolute coverage and coverage deltas.

## Scripttest as a first-class attribution axis

Scripttest attribution (Level 3) is not just a web feature. It threads
through every level because scripttests are integration tests — they
exercise real binaries end-to-end and produce real Go coverage. The
attribution question "which script command caused this coverage" is
valuable at every granularity.

```
Level 1 + scripttest:  "smoke.txtar covers 8 packages at 44%"
Level 2 + scripttest:  "smoke.txtar line 3 (exec login) covers auth.Login at 66%"
Level 3 + scripttest:  per-command attribution (shipped)
Level 4 + scripttest:  "exec login hit auth.Login 3×, exec logout hit it 1×"
Level 5 + scripttest:  source view colored by which script command hit each line
Level 6 + scripttest:  "line 42 covered by: smoke.txtar:3, regression.txtar:7"
```

## Level details

### Level 1: Package coverage (shipped)

**CLI — covtree percent:**
```
$ covtree percent -i=./coverage
github.com/tmc/covutil/covtree     44.2%  (318/720)
github.com/tmc/covutil/scripttest  61.8%  (142/230)
github.com/tmc/covutil/synthetic   38.1%   (87/228)
```

**CLI — covtree percent with scripttest:**
```
$ covtree percent -i=./coverage -scripts=./testdata/*.txtar
github.com/tmc/covutil/covtree     44.2%  smoke.txtar, commands.txtar
github.com/tmc/covutil/scripttest  61.8%  smoke.txtar
```
Each package shows which scripts contribute to its coverage.

**CLI — covdiff summary:**
```
$ covdiff -baseline=./baseline -current=./coverage
+8.7% overall (35.5% → 44.2%)
  3 improved, 1 regressed, 5 unchanged
```

**CLI — covdiff summary with scripttest:**
```
$ covdiff -baseline=./baseline -current=./coverage -scripts=./testdata/*.txtar
+8.7% overall (35.5% → 44.2%)
  new coverage from: smoke.txtar (+6.2%), commands.txtar (+2.5%)
  regression in: help.txtar (-0.0% — 1 package lost coverage)
```

**Web:** Coverage tab (shipped). Scripts tab shows per-script package
lists (shipped).

### Level 2: Function coverage (shipped)

**CLI — covtree func:**
```
$ covtree func -i=./coverage -pkg=github.com/tmc/covutil/covtree
auth.Login          66.7%  (4/6)
auth.Logout          0.0%  (0/2)
auth.ValidateToken 100.0%  (3/3)
```

**CLI — covtree func with scripttest:**
```
$ covtree func -i=./coverage -pkg=auth -scripts=./testdata/*.txtar
auth.Login          66.7%  smoke.txtar:3 (exec login)
auth.Logout          0.0%  —
auth.ValidateToken 100.0%  smoke.txtar:3 (exec login), smoke.txtar:5 (exec profile)
```
Each function shows which script lines exercised it.

**CLI — covdiff func:**
```
$ covdiff -baseline=./baseline -current=./coverage -pkg=auth
auth.Login          +22.2%  (44.4% → 66.7%)  +2 lines
auth.Logout           0.0%  (0.0% → 0.0%)
auth.ValidateToken  +33.3%  (66.7% → 100.0%) +1 line
```

**Web:** Expand package → function list (shipped). Diff tab with
function-level deltas (shipped).

### Level 3: Per-command scripttest attribution (shipped)

**CLI — covtree attr:**
```
$ covtree attr -scripts=./testdata/smoke.txtar -script-coverage=./cov-per-script
smoke.txtar:
  3  exec myapp login admin       → auth: 66.7%, session: 100.0%
  5  exec myapp profile           → auth: +0.0%, user: 82.3%
  7  exec myapp logout            → auth: +33.3% (Logout now covered)
```
This is the CLI equivalent of the Scripts tab. Each exec line shows which
packages it exercised and the delta from the previous command.

**CLI — covdiff with scripttest attribution:**
```
$ covdiff -baseline=./baseline -current=./coverage -scripts=./testdata/*.txtar
+8.7% overall
  smoke.txtar:3 (exec login)    → +4.2% (auth, session)
  smoke.txtar:7 (exec logout)   → +2.1% (auth)
  commands.txtar:2 (exec help)  → +2.4% (cli)
```
Diff output attributes the delta to specific script commands.

**Web:** Scripts tab with per-command badges (shipped).

### Level 4: Hit counts (shipped)

**CLI — covtree count:**
```
$ covtree count -i=./coverage -file=auth/login.go
  3× func Login(tok string) error {
  3×     if !valid(tok) {
  1×         return ErrInvalid
     }
  2×     session.Set(tok)
  2×     return nil
     }
  0× func Logout() {
  0×     session.Clear()
     }
```

**CLI — covtree count with scripttest:**
```
$ covtree count -i=./coverage -file=auth/login.go -scripts=./testdata/*.txtar
  3× func Login(tok string) error {       smoke:3(2×) smoke:5(1×)
  3×     if !valid(tok) {                  smoke:3(2×) smoke:5(1×)
  1×         return ErrInvalid             smoke:3(1×)
     }
  2×     session.Set(tok)                  smoke:3(1×) smoke:5(1×)
  2×     return nil                        smoke:3(1×) smoke:5(1×)
     }
  0× func Logout() {                      —
  0×     session.Clear()                   —
     }
```
Each line shows which script commands contributed to its hit count.
This requires per-command coverage data (Level 3) at block granularity.

**CLI — covdiff count:**
```
$ covdiff -baseline=./baseline -current=./coverage -file=auth/login.go --counts
  +1× func Login(tok string) error {     (2× → 3×)
  +1×     if !valid(tok) {               (2× → 3×)
  +1×         return ErrInvalid          (0× → 1×)  NEW
     }
   0×     session.Set(tok)               (2× → 2×)
   0×     return nil                     (2× → 2×)
     }
  +0× func Logout() {                   (0× → 0×)
  +0×     session.Clear()               (0× → 0×)
     }
```

**Web:** Gutter annotation on source view (shipped). Diff view shows
count deltas per block.

### Level 5: Source view (shipped)

**CLI — covtree src:**
```
$ covtree src -i=./coverage -src=. -file=auth/login.go
```
Renders source with ANSI color codes: green for covered, red for
uncovered, intensity proportional to hit count. Same information as
`covtree count` but with full source context and coloring. Think
`go tool cover -html` but for the terminal.

**CLI — covdiff src:**
```
$ covdiff -baseline=./baseline -current=./coverage -src=. -file=auth/login.go
```
Source with diff coloring: blue for newly covered, orange for lost
coverage, green/red for existing covered/uncovered.

**CLI — both with scripttest:**
Both `covtree src` and `covdiff src` accept `-scripts` to annotate
source lines with the script commands that exercise them. In terminal
output, this appears as a right-margin annotation.

**Web:** Inline source expand under function rows (shipped). Client-side
rendering from `/api/source?file=path` returning `{source, blocks}`.

### Level 6: Test-to-line attribution (future)

"Which tests cover line 42 of auth/login.go?"

This is the hardest level. It requires per-test coverage data that does not
exist in standard Go coverage output. Three approaches, from most pragmatic
to most precise:

#### Approach A: Per-test coverage profiles (covpertest)

Standalone CLI wraps `go test` to produce one profile per test:

```
$ covpertest -pkg ./auth -o ./cov-per-test/
running 12 tests...
  TestLogin            → cov-per-test/TestLogin.cov
  TestLoginBadToken    → cov-per-test/TestLoginBadToken.cov
  ...
```

Internally: `go test -run ^TestX$ -coverprofile=cov-per-test/TestX.cov`

**Tradeoffs:**
- Works with any Go version, no source changes.
- O(N) test runs. Loses parallelism and build cache warmth.
- Table-driven subtests need static enumeration.

**Cheaper first cut:** Per-package profiles give test-file-level
attribution at O(packages) cost.

#### Approach B: Static callgraph analysis

`golang.org/x/tools/go/callgraph` (CHA/RTA/VTA).

**Verdict:** Over-approximates. Useful for test selection, not attribution.
Different tool, different purpose.

#### Approach C: Runtime coverage snapshots per test (covtestmain)

Custom `TestMain` using `runtime/coverage` (Go 1.22+):

```go
import _ "github.com/tmc/covutil/covtestmain"
```

Snapshots counters before/after each test. Most precise. Requires Go
1.22+ and a blank import.

#### How per-test data flows through all surfaces

**CLI — covtree src with per-test:**
```
$ covtree src -i=./cov-per-test -src=. -file=auth/login.go
  3× func Login(tok string) error {       [TestLogin, TestLoginBadToken, TestLoginExpired]
  1×         return ErrInvalid             [TestLoginBadToken]
  2×     session.Set(tok)                  [TestLogin, TestLoginExpired]
```

**CLI — covtree src with per-test AND scripttest:**
```
$ covtree src -i=./cov-per-test -src=. -file=auth/login.go \
    -scripts=./testdata/*.txtar -script-coverage=./cov-per-script
  3× func Login(tok string) error {       tests:[TestLogin, TestLoginBadToken, TestLoginExpired]
                                           scripts:[smoke:3, smoke:5]
  1×         return ErrInvalid             tests:[TestLoginBadToken]
                                           scripts:[smoke:3]
```

**CLI — covdiff with per-test:**
```
$ covdiff -baseline=./baseline -current=./cov-per-test -file=auth/login.go
  +1×     return ErrInvalid               NEW  covered by: TestLoginBadToken
```

**Web:** Source view shows "covered by: TestX, TestY" and "exercised by:
smoke.txtar:3" on hover or as expandable annotations.

## Test redundancy analysis

Per-test coverage data (Level 6) directly enables identifying redundant
tests — tests whose coverage is a strict subset of another test's coverage.

### CLI — covredundant

```
$ covredundant -i=./cov-per-test
redundant tests (coverage is strict subset of another test):
  TestLoginBasic         ⊂ TestLoginFull           (47 blocks ⊂ 89 blocks)
  TestValidateEmpty      ⊂ TestValidateEdgeCases   (12 blocks ⊂ 34 blocks)

near-redundant tests (>90% block overlap):
  TestLogoutClean        ~ TestLogoutForced         (93% overlap, 2 unique blocks each)

unique coverage (blocks covered by exactly one test):
  TestLoginExpired       8 unique blocks (only test covering auth/login.go:48-55)
  TestRateLimiter       23 unique blocks (only test covering ratelimit/limit.go:*)
```

Three analyses, all derived from the per-test block coverage matrix:

**Strict subset:** Test A is redundant if every block it covers is also
covered by test B. Removing A loses no coverage. This is a set inclusion
check on the block sets.

**Near-redundant overlap:** Tests A and B cover >N% of the same blocks.
Neither is a strict subset, but they're mostly duplicative. Useful for
identifying tests that grew via copy-paste and could be consolidated.

**Unique coverage:** Blocks covered by exactly one test. These are the
critical tests — removing any of them causes coverage loss. Tests with
zero unique coverage are candidates for removal.

### CLI — covredundant with scripttest

```
$ covredundant -i=./cov-per-test -scripts=./testdata/*.txtar -script-coverage=./cov-per-script
redundant tests:
  TestLoginBasic         ⊂ TestLoginFull           (47 ⊂ 89 blocks)
  smoke.txtar:3          ⊂ TestLoginFull           (32 ⊂ 89 blocks)

unique coverage by source:
  unit tests:     142 unique blocks across 8 tests
  scripttests:     67 unique blocks across 5 scripts
  overlap:         38 blocks covered by both unit tests and scripttests
```

Scripttest commands are treated as tests for redundancy analysis.
This answers: "does this integration test exercise anything that unit
tests don't already cover?"

### Web — redundancy view

New section in Coverage tab or a fourth tab:

```
Tests sorted by unique coverage:
  TestRateLimiter       23 unique blocks  ████████████
  TestLoginExpired       8 unique blocks  ████
  TestLogoutForced       2 unique blocks  █
  TestLoginBasic         0 unique blocks  — (redundant with TestLoginFull)
  smoke.txtar:3          0 unique blocks  — (redundant with TestLoginFull)
```

### Implementation

Redundancy analysis requires:
1. Per-test block sets (from covpertest or covtestmain)
2. Set operations: intersection, subset check, symmetric difference
3. Optional: per-script block sets from cmd-N/ subdirectories

The core algorithm is O(N² × B) where N = number of tests and B = blocks
per test. For typical test suites (<500 tests, <10K blocks) this completes
in milliseconds. For large suites, precompute a block→test inverted index
to make subset checks O(B) per pair.

```go
// covredundant/redundancy.go

// TestCoverage maps a test name to its covered block set.
type TestCoverage struct {
    Name   string
    Blocks map[BlockKey]bool  // set of covered blocks
    Source string             // "unit", "scripttest:smoke.txtar:3", etc.
}

// BlockKey identifies a coverage block by file and position.
type BlockKey struct {
    File                       string
    StartLine, StartCol        uint32
    EndLine, EndCol            uint32
}

// FindRedundant returns tests whose coverage is a strict subset of another.
func FindRedundant(tests []TestCoverage) []RedundantPair

// FindOverlap returns test pairs with >threshold block overlap.
func FindOverlap(tests []TestCoverage, threshold float64) []OverlapPair

// FindUnique returns blocks covered by exactly one test.
func FindUnique(tests []TestCoverage) map[string][]BlockKey
```

### Recommended sequence

```
Phase  Tool          Prerequisite      Effort
─────  ────────────  ────────────────  ──────────────
  6a   covpertest    none              ~300 lines Go
  6b   covtestmain   Go 1.22+          ~400 lines Go
  6c   covtree src   6a or 6b data     ~50 lines JS
  6d   covdiff       6a or 6b data     ~100 lines Go
  6e   covredundant  6a or 6b data     ~250 lines Go
```

Don't build 6b before validating demand with 6a. Don't build 6c-6e
before having per-test data from either 6a or 6b.

## CLI tool summary

```
Tool           Purpose                                  Status
─────────────  ───────────────────────────────────────   ──────
covtree pct    package-level coverage rates              shipped
covtree func   function-level coverage rates             shipped
covtree attr   scripttest → Go coverage attribution      design (CLI)
covtree count  per-line hit counts                       shipped (web), design (CLI)
covtree src    source view with coverage coloring        shipped (web), design (CLI)
covdiff        diff two coverage snapshots               shipped (basic)
covdiff func   diff at function level                    design
covdiff src    diff with source coloring                 design
covdiff --scripts   attribute diffs to script commands   design
covdiff --counts    show count deltas                    design
covpertest     generate per-test coverage profiles       design
covtestmain    runtime per-test coverage snapshots       design
covredundant   identify redundant/overlapping tests      design
covtree-web    interactive web exploration               shipped
```

New covtree subcommands (`attr`, `count`, `src`) share the same data
model as covtree-web but render to terminal with ANSI codes. The web
viewer is never the only way to access attribution data.

## How the levels compose — full example

```
CLI: covtree src -i=./coverage -src=. -file=auth/login.go \
       -scripts=./testdata/*.txtar -script-coverage=./cov-per-script

     1  package auth
     2
     3  // Login authenticates a user.
  3× 4  func Login(tok string) error {         scripts:[smoke:3(2×), smoke:5(1×)]
  3× 5      if !valid(tok) {                   scripts:[smoke:3(2×), smoke:5(1×)]
  1× 6          return ErrInvalid              scripts:[smoke:3(1×)]
     7      }
  2× 8      session.Set(tok)                   scripts:[smoke:3(1×), smoke:5(1×)]
  2× 9      return nil                         scripts:[smoke:3(1×), smoke:5(1×)]
    10  }
    11
  0× 12  func Logout() {
  0× 13      session.Clear()
    14  }

With per-test data (Level 6):

  1× 6          return ErrInvalid              tests:[TestLoginBadToken]
                                                scripts:[smoke:3]
  2× 8      session.Set(tok)                   tests:[TestLogin, TestLoginExpired]
                                                scripts:[smoke:3, smoke:5]
```

Diff variant:

```
CLI: covdiff -baseline=./baseline -current=./coverage -src=. \
       -file=auth/login.go -scripts=./testdata/*.txtar --counts

     3  // Login authenticates a user.
 +1× 4  func Login(tok string) error {         (2× → 3×)  smoke:5(+1×)
 +1× 5      if !valid(tok) {                   (2× → 3×)  smoke:5(+1×)
 +1× 6          return ErrInvalid              (0× → 1×)  NEW  smoke:3(+1×)
     7      }
  0× 8      session.Set(tok)                   (2× → 2×)
  0× 9      return nil                         (2× → 2×)
    10  }
```

## What NOT to build

- **CI trend analysis.** Coverage over time across runs. Different
  problem, belongs in CI dashboards (Grafana, etc.), not covtree.

- **Automatic test selection.** "Which tests to re-run after this
  change." Approach B's domain — build system integration, not coverage
  viewing.

- **Coverage-guided fuzzing.** Different domain.

- **Unified "attribution" abstraction.** Unit test attribution and
  scripttest attribution are different data sources with different
  collection mechanisms. Keep them as separate flags/axes, not a
  single polymorphic system.

## Dependencies

| Level | New code | New dependencies | Status |
|-------|----------|-----------------|--------|
| 4     | ~15 lines JS in template.go | none | shipped |
| 5     | ~200 Go + ~60 JS | none (reads go.mod manually) | shipped |
| 6a    | cmd/covpertest CLI | none | design |
| 6b    | covtestmain package | Go 1.22+ runtime/coverage | design |
| 6c    | ~50 lines JS in template.go | data from 6a or 6b | design |
| 6d    | ~100 lines Go in covdiff | data from 6a or 6b | design |
| 6e    | cmd/covredundant CLI (~250 Go) | data from 6a or 6b | design |
