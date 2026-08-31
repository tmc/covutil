package synthetic

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func ExampleWithSpanID() {
	ctx := WithSpanID(context.Background(), "span-1234")
	spanID, ok := SpanIDFromContext(ctx)
	fmt.Println(spanID, ok)

	// Output:
	// span-1234 true
}

func TestScriptTrackerContext(t *testing.T) {
	tracker := NewScriptTracker()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := tracker.ParseAndTrackContext(ctx, "exec go version\n", "workflow.txtar", "scripttest", "ctx-test")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("ParseAndTrackContext error = %v, want context.Canceled", err)
	}

	if len(tracker.coverages) != 0 {
		t.Fatalf("canceled ParseAndTrackContext recorded %d coverages, want 0", len(tracker.coverages))
	}

	if err := tracker.ParseAndTrackContext(context.Background(), "exec go version\n", "workflow.txtar", "scripttest", "ctx-test"); err != nil {
		t.Fatalf("ParseAndTrackContext with background context failed: %v", err)
	}
	tracker.TrackExecutionContext(ctx, "workflow.txtar", "ctx-test", 1)

	coverage := tracker.coverages["ctx-test:workflow.txtar"]
	if coverage == nil {
		t.Fatal("coverage was not recorded")
	}
	if coverage.ExecutedLines[1] {
		t.Fatal("canceled TrackExecutionContext marked line executed")
	}

	spanCtx := WithSpanID(context.Background(), "span-script")
	tracker.TrackExecutionContext(spanCtx, "workflow.txtar", "ctx-test", 1)
	pod, err := tracker.GeneratePod()
	if err != nil {
		t.Fatalf("GeneratePod failed: %v", err)
	}
	if got := pod.Labels["span_id"]; got != "span-script" {
		t.Fatalf("span_id label = %q, want span-script", got)
	}
}

func TestBasicTrackerTrackContext(t *testing.T) {
	tracker := NewBasicTracker()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	tracker.TrackContext(ctx, "artifact.sh", "1", true)
	if len(tracker.coverages) != 0 {
		t.Fatalf("canceled TrackContext recorded %d coverages, want 0", len(tracker.coverages))
	}

	tracker.TrackContext(context.Background(), "artifact.sh", "1", true)
	if len(tracker.coverages) != 1 {
		t.Fatalf("TrackContext recorded %d coverages, want 1", len(tracker.coverages))
	}
	pod, err := tracker.GeneratePod()
	if err != nil {
		t.Fatalf("GeneratePod failed: %v", err)
	}
	if _, ok := pod.Labels["span_id"]; ok {
		t.Fatal("background TrackContext set span_id label")
	}

	tracker = NewBasicTracker()
	tracker.TrackContext(WithSpanID(context.Background(), "span-basic"), "artifact.sh", "1", true)
	pod, err = tracker.GeneratePod()
	if err != nil {
		t.Fatalf("GeneratePod with span failed: %v", err)
	}
	if got := pod.Labels["span_id"]; got != "span-basic" {
		t.Fatalf("span_id label = %q, want span-basic", got)
	}

	tracker.TrackContext(WithSpanID(context.Background(), "span-other"), "artifact.sh", "2", true)
	pod, err = tracker.GeneratePod()
	if err != nil {
		t.Fatalf("GeneratePod with multiple spans failed: %v", err)
	}
	if _, ok := pod.Labels["span_id"]; ok {
		t.Fatal("multiple-span pod set singular span_id label")
	}
	if got := pod.Labels["span_id_count"]; got != "2" {
		t.Fatalf("span_id_count label = %q, want 2", got)
	}
}
