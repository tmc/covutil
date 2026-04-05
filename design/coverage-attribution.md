# Coverage Attribution — Full Path

Status: design document (2026-04-05)

This document describes the full attribution path from "aggregate coverage
number" to "which test covers which line of which file." Each level builds
on the previous one. Levels 1-5 are shipped. Level 6 is future work.

## The six levels of attribution

```
Level  Question answered                      Granularity        Status
─────  ──────────────────────────────────────  ─────────────────  ──────
  1    What % of my code is covered?           package            shipped
  2    Which functions are covered?             function           shipped
  3    Which scripttest command covered what?   per-exec-command   shipped
  4    How many times was each line hit?        line + count       shipped
  5    What does the covered source look like?  line + source      shipped
  6    Which test covers which line?            test × line        future
```

### Level 1: Package coverage (shipped)

`covtree-web -i=./coverage` → Coverage tab shows per-package rates.

Data: `CoverageTree` loaded from GOCOVERDIR pods or text profiles.

### Level 2: Function coverage (shipped)

Expand a package → see per-function rates.

Data: `FunctionNode` with `CoverageRate`, `TotalLines`, `CoveredLines`
derived from `CoverableUnitNode` blocks.

### Level 3: Per-command scripttest attribution (shipped)

Scripts tab → click exec line → see which packages that command exercised.

Data: Per-command GOCOVERDIR subdirectories (`cmd-N/`) created by
`wrapExecCmd` in `scripttest/commandhook.go`. Each subdirectory is loaded
as an independent `CoverageTree` and correlated with the Nth exec line.

See `design/per-command-coverage.md` for the full design.

### Level 4: Hit counts (shipped)

Source view shows execution count per line in a gutter column between
line numbers and source text. Lines without coverage data show blank.

Data: `CoverableUnitNode.Count` mapped to per-line max count via block
start/end line ranges. Displayed as a green count in the gutter.

### Level 5: Source view (shipped)

Click a function in the Coverage tab → source file appears inline below
the function row with line-by-line coverage coloring (green=covered,
red=uncovered, gray=not instrumented).

**Implementation:**
- `-src` flag (default CWD). Module path read from `go.mod`.
- `/api/source?file=path` returns `{source, blocks}` with path traversal
  guard (`filepath.Rel` + reject `..`).
- Client-side rendering: JS walks blocks, paints spans per line.
- Source cached per file in the client to avoid repeat fetches.
- Inline expand under function rows, not a new tab.

### Level 6: Test-to-line attribution (future)

"Which tests cover line 42 of auth/login.go?"

This is the hardest level. It requires per-test coverage data that does not
exist in standard Go coverage output. Three approaches, from most pragmatic
to most precise:

#### Approach A: Per-test coverage profiles

A standalone tool (`covpertest`) wraps `go test` to produce one coverage
profile per test:

```
covpertest -pkg ./auth -o ./cov-per-test/
```

Internally:

```
for each TestX in the package:
    go test -run ^TestX$ -coverprofile=cov-per-test/TestX.cov ./auth
```

covtree-web loads all profiles from the directory. Each profile carries its
test name (derived from filename). The source view can then show: "line 42
is covered by TestLogin, TestLoginExpired."

**Tradeoffs:**
- Works with any Go version, no source changes.
- O(N) test runs where N = number of tests. Loses parallelism and build
  cache warmth. A package with 200 tests that takes 30s in parallel could
  take 20+ minutes sequentially.
- Table-driven subtests: `-run ^TestX$/subtest` works but requires
  enumerating subtests, which isn't always possible statically.

**Mitigation for cost:** Run per-package, not per-test, as a cheaper first
cut. This gives "TestLogin is in auth_test.go which covers line 42" — not
per-test, but per-test-file. Much cheaper: O(packages) not O(tests).

#### Approach B: Static callgraph analysis

Use `golang.org/x/tools/go/callgraph` (CHA/RTA/VTA) to determine which
functions each test can reach.

**Tradeoffs:**
- Fast: no extra test runs. Analysis runs once on the source.
- Over-approximates: reports functions that *could* be called, not ones
  that *were* called. Interface dispatch and dynamic calls inflate results.
- No line-level precision: knows "TestX can call Login()" but not which
  blocks within Login() are exercised.
- Fails on table-driven tests: the same callgraph path covers different
  code depending on input data.

**Verdict:** Useful for "which tests might be affected by this change"
(test selection), not for "which tests actually cover this line"
(attribution). Different tool, different purpose.

#### Approach C: Runtime coverage snapshots per test

Custom `TestMain` that hooks `testing.T` and snapshots coverage counters
before/after each test using `runtime/coverage` (Go 1.22+).

```go
// covtestmain provides a TestMain wrapper that captures per-test coverage.
//
//     import _ "github.com/tmc/covutil/covtestmain"
//
// With -cover, each test's coverage delta is written to
// $GOCOVERDIR/per-test/<TestName>/.
func TestMain(m *testing.M) {
    // ... hook each test with before/after counter snapshots
}
```

**Tradeoffs:**
- Most precise: actual per-test coverage at block level.
- Requires Go 1.22+ for `runtime/coverage.WriteCounters` / `ClearCounters`.
- Requires modifying test setup (blank import or custom TestMain).
  Packages that already have TestMain need manual integration.
- `ClearCounters()` between tests means tests are measured in isolation,
  not cumulatively. This is correct for attribution but loses information
  about counter interactions.

**Verdict:** The right long-term approach. Ship as `covtestmain` package.
The blank-import pattern minimizes source changes. Packages with existing
TestMain can call `covtestmain.Wrap(m)` explicitly.

### Recommended path for Level 6

```
Phase   What                            When
─────   ──────────────────────────────   ──────────────
  6a    covpertest CLI (Approach A)      when someone asks
        per-package profiles as cheap    for test attribution
        first cut

  6b    covtestmain (Approach C)         when per-package is
        per-test runtime snapshots       too coarse or too slow
        Go 1.22+ only

  6c    covtree-web source view          after 6a or 6b lands
        "covered by: TestX, TestY"       UI change only
        overlay on Level 5 source view
```

Don't build 6b before validating demand with 6a. Don't build 6c before
having per-test data from either 6a or 6b.

## How the levels compose

```
covtree-web source view for auth/login.go:

     1  package auth
     2
     3  // Login authenticates a user.          ← not executable
  3× 4  func Login(tok string) error {         ← hit 3 times (Level 4)
  3× 5      if !valid(tok) {                   ← covered (green, Level 5)
  1× 6          return ErrInvalid              ← covered by: TestLoginBadToken (Level 6)
     7      }
  2× 8      session.Set(tok)                   ← covered by: TestLogin, TestLoginRefresh (Level 6)
  2× 9      return nil
    10  }
    11
  0× 12  func Logout() {                       ← not covered (red, Level 5)
  0× 13      session.Clear()                   ← this line: 0 hits (Level 4)
    14  }
```

Scripttest attribution (Level 3) provides a different axis:

```
Scripts tab → smoke.txtar:
    3  exec myapp login admin      ← [2 pkgs] auth: 66%, session: 100%
    5  exec myapp logout           ← [1 pkg]  auth: +33% (Logout now covered)
```

These two axes (test attribution and scripttest attribution) are
complementary. One answers "which unit test covers this line," the other
answers "which integration test scenario covers this line."

## What NOT to build

- **Continuous coverage tracking across CI runs.** This is a different
  problem (coverage trend analysis) that belongs in CI tooling, not the
  viewer. covdiff handles the comparison case.

- **Automatic test selection** ("which tests should I re-run after
  changing this file"). This is Approach B's natural home but it's a
  build system integration, not a coverage viewer feature.

- **Coverage-guided fuzzing integration.** Different domain entirely.

## Dependencies

| Level | New code | New dependencies | Status |
|-------|----------|-----------------|--------|
| 4     | ~15 lines JS in template.go | none | shipped |
| 5     | ~200 Go + ~60 JS | none (reads go.mod manually) | shipped |
| 6a    | new cmd/covpertest CLI | none | future |
| 6b    | new covtestmain package | Go 1.22+ runtime/coverage | future |
| 6c    | ~50 lines JS in template.go | data from 6a or 6b | future |
