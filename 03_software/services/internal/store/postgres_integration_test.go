// SPDX-License-Identifier: Apache-2.0

package store

import (
	"context"
	"os"
	"testing"
)

// TestPostgresListRunsPagination exercises the real PostgresStore.ListRuns
// dynamic SQL (WHERE builder, COUNT vs paged SELECT placeholder numbering,
// LIMIT/OFFSET) against a live database — coverage the MemoryStore unit test
// cannot give. Opt-in: set DATABASE_URL (the CI `go` job does, after migrations).
func TestPostgresListRunsPagination(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("set DATABASE_URL to run the Postgres store integration test")
	}
	ctx := context.Background()
	s, err := NewPostgresStore(ctx, dsn)
	if err != nil {
		t.Fatalf("NewPostgresStore: %v", err)
	}

	const tag = "itest-pg-pagination"
	cleanup := func() {
		// In-package test: reach the unexported handle to purge this test's runs
		// so the run is idempotent even on a non-fresh database.
		_, _ = s.db.ExecContext(ctx,
			`DELETE FROM runs WHERE id IN (SELECT run_id FROM run_tags WHERE tag = $1)`, tag)
	}
	cleanup()
	defer cleanup()

	// 5 runs under a unique tag: 3 manual, 2 sweep (newest last).
	for _, mode := range []string{"manual", "sweep", "manual", "sweep", "manual"} {
		if _, err := s.StartRun(ctx, RunStart{Mode: mode, Tags: []string{tag}}); err != nil {
			t.Fatalf("StartRun: %v", err)
		}
		if _, err := s.StopActiveRun(ctx); err != nil {
			t.Fatalf("StopActiveRun: %v", err)
		}
	}
	q := func(extra RunQuery) RunQuery { extra.Tag = NormalizeTag(tag); return extra }

	// Total counts every match; limit bounds the page; newest-first.
	page, total, err := s.ListRuns(ctx, q(RunQuery{Limit: 2}))
	if err != nil {
		t.Fatalf("ListRuns: %v", err)
	}
	if total != 5 {
		t.Fatalf("total = %d, want 5", total)
	}
	if len(page) != 2 {
		t.Fatalf("page len = %d, want 2 (limit honored)", len(page))
	}
	if page[0].ID <= page[1].ID {
		t.Fatalf("page not newest-first: %d, %d", page[0].ID, page[1].ID)
	}

	// Offset advances the window; total unchanged.
	page2, total2, err := s.ListRuns(ctx, q(RunQuery{Limit: 2, Offset: 2}))
	if err != nil {
		t.Fatalf("ListRuns offset: %v", err)
	}
	if total2 != 5 || len(page2) != 2 || page2[0].ID == page[0].ID {
		t.Fatalf("offset window wrong: total=%d len=%d firstID=%d", total2, len(page2), page2[0].ID)
	}

	// Mode filter narrows both page and total (COUNT uses the same WHERE).
	manual, mtotal, err := s.ListRuns(ctx, q(RunQuery{Mode: "manual"}))
	if err != nil {
		t.Fatalf("ListRuns mode: %v", err)
	}
	if mtotal != 3 || len(manual) != 3 {
		t.Fatalf("mode=manual: len=%d total=%d, want 3/3", len(manual), mtotal)
	}

	// Offset beyond the match count: empty page, true total.
	empty, total3, err := s.ListRuns(ctx, q(RunQuery{Offset: 99}))
	if err != nil {
		t.Fatalf("ListRuns big offset: %v", err)
	}
	if len(empty) != 0 || total3 != 5 {
		t.Fatalf("beyond-end: len=%d total=%d, want 0/5", len(empty), total3)
	}
}
