module github.com/tmc/covutil/internal/testprogram/scripttest_integration

go 1.24

require (
	github.com/tmc/covutil v0.0.0-20250522021635-a4274b719517
	rsc.io/script v0.0.2
)

require golang.org/x/tools v0.33.0 // indirect

replace github.com/tmc/covutil => ../../..
