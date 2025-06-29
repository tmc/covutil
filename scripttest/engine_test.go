package scripttest

import (
	"testing"
	"time"
)

func TestNewCoverageEngine(t *testing.T) {
	engine := NewCoverageEngine(
		WithCoverageMode(ModeHarness),
		WithIsolation(true),
		WithTimeout(10*time.Second),
	)

	if engine.mode != ModeHarness {
		t.Errorf("Expected mode %s, got %s", ModeHarness, engine.mode)
	}

	if !engine.isolation {
		t.Error("Expected isolation to be enabled")
	}

	if engine.timeout != 10*time.Second {
		t.Errorf("Expected timeout %v, got %v", 10*time.Second, engine.timeout)
	}
}

func TestCoverageEngineStats(t *testing.T) {
	engine := NewCoverageEngine()
	stats := engine.GetStats()

	if stats["mode"] != string(ModeAuto) {
		t.Errorf("Expected mode %s in stats", ModeAuto)
	}

	if stats["isolation"] != true {
		t.Error("Expected isolation to be true in stats")
	}

	if stats["tests_run"] != 0 {
		t.Error("Expected tests_run to be 0 initially")
	}
}

func TestCollectCoverage(t *testing.T) {
	engine := NewCoverageEngine()
	coverage, err := engine.CollectCoverage()
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if coverage == nil {
		t.Error("Expected coverage to be non-nil")
	}

	if len(coverage.Pods) != 0 {
		t.Error("Expected empty coverage initially")
	}
}