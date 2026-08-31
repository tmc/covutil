package integration

import (
	"errors"
	"testing"
	"time"
)

func TestNewFramework(t *testing.T) {
	framework := NewFramework(
		ModeBoth,
		WithEnvironment(map[string]string{"TEST": "true"}),
	)

	if framework.mode != ModeBoth {
		t.Errorf("Expected mode %s, got %s", ModeBoth, framework.mode)
	}

	if framework.environment["TEST"] != "true" {
		t.Error("Expected TEST environment variable to be set")
	}

	if framework.services == nil {
		t.Error("Expected services map to be initialized")
	}

	if framework.coverage == nil {
		t.Error("Expected coverage slice to be initialized")
	}
}

func TestTestSpec(t *testing.T) {
	spec := TestSpec{
		Name:    "test-service",
		Type:    TypeIntegration,
		Binary:  "./test-binary",
		Args:    []string{"--test"},
		Timeout: 30 * time.Second,
		Port:    8080,
		Environment: map[string]string{
			"ENV": "test",
		},
	}

	if spec.Name != "test-service" {
		t.Errorf("Expected name 'test-service', got %s", spec.Name)
	}

	if spec.Type != TypeIntegration {
		t.Errorf("Expected type %s, got %s", TypeIntegration, spec.Type)
	}

	if spec.Port != 8080 {
		t.Errorf("Expected port 8080, got %d", spec.Port)
	}
}

func TestFrameworkGetCoverage(t *testing.T) {
	framework := NewFramework(ModeAuto)
	coverage := framework.GetCoverage()

	if coverage == nil {
		t.Error("Expected coverage to be non-nil")
	}

	if len(coverage.Pods) != 0 {
		t.Error("Expected empty coverage initially")
	}
}

func TestFrameworkCleanup(t *testing.T) {
	framework := NewFramework(ModeAuto)
	err := framework.Cleanup()

	if err != nil {
		t.Errorf("Expected no error during cleanup, got %v", err)
	}
}

func TestFrameworkRunTestNotImplemented(t *testing.T) {
	framework := NewFramework(ModeAuto)
	result, err := framework.RunTest(TestSpec{Name: "unit", Type: TypeUnit})
	if !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("RunTest error = %v, want ErrNotImplemented", err)
	}
	if result == nil {
		t.Fatal("RunTest returned nil result")
	}
	if result.Success {
		t.Fatal("RunTest reported success for unimplemented runner")
	}
}
