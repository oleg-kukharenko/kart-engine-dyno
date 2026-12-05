// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"testing"
)

// ListRuns must page and filter at the store layer: Limit/Offset bound the
// returned slice while the reported total counts every match, and filters
// (mode, tag) narrow both.
func TestMemoryStoreListRunsPaginateAndFilter(t *testing.T) {
	s := NewMemoryStore()
	ctx := context.Background()

	// 5 runs: 3 manual (two tagged "baseline"), 2 sweep.
	seed := []struct {
		mode string
		tags []string
	}{
		{"manual", []string{"baseline"}},
		{"sweep", nil},
		{"manual", []string{"baseline"}},
		{"sweep", []string{"race"}},
		{"manual", nil},
	}
	for _, r := range seed {
		if _, err := s.StartRun(ctx, RunStart{Mode: r.mode, Tags: r.tags}); err != nil {
			t.Fatalf("StartRun: %v", err)
		}
		if _, err := s.StopActiveRun(ctx); err != nil {
			t.Fatalf("StopActiveRun: %v", err)
		}
	}

	// No filter: total is all 5; a limit of 2 returns the 2 newest.
	page, total, err := s.ListRuns(ctx, RunQuery{Limit: 2})
	if err != nil {
		t.Fatalf("ListRuns: %v", err)
	}
	if total != 5 {
		t.Fatalf("total = %d, want 5", total)
	}
	if len(page) != 2 {
		t.Fatalf("page len = %d, want 2 (limit honored)", len(page))
	}
	// Newest-first: last seeded run (mode manual, no tags) has the highest id.
	if page[0].ID <= page[1].ID {
		t.Fatalf("page not newest-first: ids %d, %d", page[0].ID, page[1].ID)
	}

	// Offset past the page walks to older runs without changing total.
	page2, total2, err := s.ListRuns(ctx, RunQuery{Limit: 2, Offset: 2})
	if err != nil {
		t.Fatalf("ListRuns offset: %v", err)
	}
	if total2 != 5 {
		t.Fatalf("total with offset = %d, want 5", total2)
	}
	if len(page2) != 2 || page2[0].ID == page[0].ID {
		t.Fatalf("offset did not advance the window: got ids %v", []int64{page2[0].ID, page2[1].ID})
	}

	// Offset beyond the match count yields an empty page but the true total.
	empty, total3, err := s.ListRuns(ctx, RunQuery{Offset: 99})
	if err != nil {
		t.Fatalf("ListRuns big offset: %v", err)
	}
	if len(empty) != 0 || total3 != 5 {
		t.Fatalf("beyond-end page = %d runs total %d, want 0 runs total 5", len(empty), total3)
	}

	// Tag filter: only the two "baseline" runs match; total reflects the filter.
	tagged, tagTotal, err := s.ListRuns(ctx, RunQuery{Tag: "baseline"})
	if err != nil {
		t.Fatalf("ListRuns tag: %v", err)
	}
	if tagTotal != 2 || len(tagged) != 2 {
		t.Fatalf("tag filter = %d runs total %d, want 2/2", len(tagged), tagTotal)
	}
	for _, r := range tagged {
		if r.Mode != "manual" {
			t.Fatalf("baseline run has mode %q, want manual", r.Mode)
		}
	}

	// Mode filter narrows to the 3 manual runs.
	if _, manualTotal, err := s.ListRuns(ctx, RunQuery{Mode: "manual"}); err != nil || manualTotal != 3 {
		t.Fatalf("mode filter total = %d (err %v), want 3", manualTotal, err)
	}
}

func TestMemoryStoreAppendSamplesRejectsMixedRunIDs(t *testing.T) {
	s := NewMemoryStore()
	ctx := context.Background()
	first, err := s.StartRun(ctx, RunStart{Mode: "manual"})
	if err != nil {
		t.Fatalf("start first: %v", err)
	}
	second, err := s.StartRun(ctx, RunStart{Mode: "manual"})
	if err != nil {
		t.Fatalf("start second: %v", err)
	}

	_, err = s.AppendSamples(ctx, []TelemetrySample{
		{RunID: first.ID, RPM: 1000},
		{RunID: second.ID, RPM: 2000},
	})
	if err == nil {
		t.Fatal("AppendSamples accepted mixed run_id batch")
	}
}

func TestMemoryStoreListSamplesDownsampled(t *testing.T) {
	s := NewMemoryStore()
	ctx := context.Background()
	run, err := s.StartRun(ctx, RunStart{Mode: "sweep"})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	const n = 100
	for i := 0; i < n; i++ {
		if _, err := s.AppendSample(ctx, TelemetrySample{RunID: run.ID, RPM: float64(i)}); err != nil {
			t.Fatalf("append %d: %v", i, err)
		}
	}

	// limit <= 0 returns everything (parity with ListSamples).
	all, err := s.ListSamplesDownsampled(ctx, run.ID, 0)
	if err != nil {
		t.Fatalf("downsample 0: %v", err)
	}
	if len(all) != n {
		t.Fatalf("limit 0 returned %d samples, want %d", len(all), n)
	}

	// A limit bounds the result to ~limit samples (at most limit+1) and always
	// keeps the first and last so the curve endpoints are preserved.
	const limit = 10
	got, err := s.ListSamplesDownsampled(ctx, run.ID, limit)
	if err != nil {
		t.Fatalf("downsample %d: %v", limit, err)
	}
	if len(got) == 0 || len(got) > limit+1 {
		t.Fatalf("downsample returned %d samples, want 1..%d", len(got), limit+1)
	}
	if got[0].RPM != 0 || got[len(got)-1].RPM != float64(n-1) {
		t.Fatalf("endpoints not preserved: first=%v last=%v", got[0].RPM, got[len(got)-1].RPM)
	}
	// Result must stay in the original (time) order.
	for i := 1; i < len(got); i++ {
		if got[i].RPM <= got[i-1].RPM {
			t.Fatalf("samples out of order at %d: %v then %v", i, got[i-1].RPM, got[i].RPM)
		}
	}

	// A limit >= sample count is a no-op.
	full, err := s.ListSamplesDownsampled(ctx, run.ID, n+5)
	if err != nil {
		t.Fatalf("downsample n+5: %v", err)
	}
	if len(full) != n {
		t.Fatalf("limit > n returned %d samples, want %d", len(full), n)
	}
}
