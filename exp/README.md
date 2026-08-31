# Experimental Coverage Utilities

This directory holds experimental material for working with Go test coverage
profiles.

## Promoted commands

The former `exp/cmd` command sources have moved to supported commands under
`../cmd`.

Use:

```
go install github.com/tmc/covutil/cmd/covanalyze@latest
go install github.com/tmc/covutil/cmd/covcompare@latest
go install github.com/tmc/covutil/cmd/covdiff@latest
```

## Testing

Run the promoted command tests from the repository root:

	go test ./cmd/covanalyze ./cmd/covcompare ./cmd/covdiff

## Usage

Each promoted command accepts standard Go coverage profiles.
Generate a profile with:

	go test -coverprofile=coverage.out ./...

Then analyze with any of the tools above.

### Examples

Compare legacy and scripttest coverage:

```bash
covcompare -legacy legacy.out -scripttest scripttest.out
```

Analyze a profile with the Go implementation:

```bash
covanalyze -go -analyze -profile coverage.out
```

Show coverage differences:

```bash
covdiff baseline.out current.out
```
