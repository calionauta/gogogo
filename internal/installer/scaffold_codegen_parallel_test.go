package installer

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestScaffoldCodegenRunsInParallel pins the fast proof's codegen half: templ
// and sqlc overlap when both apply (their outputs are disjoint), a failure in
// one cancels and joins the other, errors are reported in a fixed order
// regardless of which finished first, and either tool being absent is a clean
// skip.
func TestScaffoldCodegenRunsInParallel(t *testing.T) {
	oldTempl, oldSQLC := proveTemplRun, proveSQLCRun
	t.Cleanup(func() { proveTemplRun, proveSQLCRun = oldTempl, oldSQLC })

	// templTree is a tree that carries templ (hasTemplTool reads go.mod).
	templDir := t.TempDir()
	writeFile(t, filepath.Join(templDir, "go.mod"),
		"module example.com/x\n\ngo 1.27.5\n\nrequire github.com/a-h/templ v0.3.1020\n")
	plainDir := t.TempDir()
	writeFile(t, filepath.Join(plainDir, "go.mod"), "module example.com/x\n\ngo 1.27.5\n")

	t.Run("both generators overlap", func(t *testing.T) { testCodegenOverlap(t, templDir) })
	t.Run("templ failure cancels sqlc and reports templ", func(t *testing.T) { testTemplFailureCancelsSQLC(t, templDir) })
	t.Run("sqlc failure cancels templ and reports sqlc", func(t *testing.T) { testSQLCFailureCancelsTempl(t, templDir) })
	t.Run("templ absent runs only sqlc", func(t *testing.T) { testTemplAbsentRunsOnlySQLC(t, plainDir) })
	t.Run("sqlc absent skips cleanly", func(t *testing.T) { testSQLCAbsentSkipsCleanly(t, templDir) })
}

func testCodegenOverlap(t *testing.T, templDir string) {
	t.Helper()
	started := make(chan string, 2)
	release := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	defer unblock()
	proveTemplRun = func(ctx context.Context, _ string) ([]byte, error) {
		started <- "templ"
		select {
		case <-release:
			return nil, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	proveSQLCRun = func(ctx context.Context, _ string) (bool, error) {
		started <- "sqlc"
		select {
		case <-release:
			return true, nil
		case <-ctx.Done():
			return false, ctx.Err()
		}
	}
	done := make(chan error, 1)
	go func() { done <- proveCodegen(context.Background(), templDir, true, &strings.Builder{}) }()
	seen := map[string]bool{}
	deadline := time.After(5 * time.Second)
	for len(seen) < 2 {
		select {
		case name := <-started:
			seen[name] = true
		case <-deadline:
			unblock()
			t.Fatalf("generators did not overlap: started %v (sequential codegen blocks the second)", seen)
		}
	}
	unblock()
	if err := <-done; err != nil {
		t.Fatalf("concurrent codegen failed: %v", err)
	}
	if !seen["templ"] || !seen["sqlc"] {
		t.Fatalf("expected both generators to start, got %v", seen)
	}
}

func testTemplFailureCancelsSQLC(t *testing.T, templDir string) {
	t.Helper()
	var templDone, sqlcDone atomic.Bool
	var sqlcCanceled atomic.Bool
	proveTemplRun = func(context.Context, string) ([]byte, error) {
		defer templDone.Store(true)
		return []byte("page.templ: broken"), errors.New("exit status 1")
	}
	proveSQLCRun = func(ctx context.Context, _ string) (bool, error) {
		defer sqlcDone.Store(true)
		<-ctx.Done()
		sqlcCanceled.Store(true)
		return false, ctx.Err()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := proveCodegen(ctx, templDir, true, &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), "templ generate failed") ||
		!strings.Contains(err.Error(), "page.templ: broken") {
		t.Fatalf("want templ failure with its output, got %v", err)
	}
	if !sqlcCanceled.Load() {
		t.Error("templ failure did not cancel the sqlc sibling")
	}
	if !templDone.Load() || !sqlcDone.Load() {
		t.Errorf("generators not joined: templDone=%v sqlcDone=%v", templDone.Load(), sqlcDone.Load())
	}
}

func testSQLCFailureCancelsTempl(t *testing.T, templDir string) {
	t.Helper()
	var templDone, sqlcDone atomic.Bool
	var templCanceled atomic.Bool
	proveTemplRun = func(ctx context.Context, _ string) ([]byte, error) {
		defer templDone.Store(true)
		<-ctx.Done()
		templCanceled.Store(true)
		return nil, ctx.Err()
	}
	proveSQLCRun = func(context.Context, string) (bool, error) {
		defer sqlcDone.Store(true)
		return false, errors.New("sqlc boom")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := proveCodegen(ctx, templDir, true, &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), "sqlc generate failed") ||
		!strings.Contains(err.Error(), "sqlc boom") {
		t.Fatalf("want the real sqlc failure, got %v", err)
	}
	if strings.Contains(err.Error(), "templ generate failed") {
		t.Errorf("a canceled sibling must not mask the sqlc failure: %v", err)
	}
	if !templCanceled.Load() {
		t.Error("sqlc failure did not cancel the templ sibling")
	}
	if !templDone.Load() || !sqlcDone.Load() {
		t.Errorf("generators not joined: templDone=%v sqlcDone=%v", templDone.Load(), sqlcDone.Load())
	}
}

func testTemplAbsentRunsOnlySQLC(t *testing.T, plainDir string) {
	t.Helper()
	var templCalls, sqlcCalls atomic.Int32
	proveTemplRun = func(context.Context, string) ([]byte, error) {
		templCalls.Add(1)
		return nil, nil
	}
	proveSQLCRun = func(context.Context, string) (bool, error) {
		sqlcCalls.Add(1)
		return true, nil
	}
	if err := proveCodegen(context.Background(), plainDir, true, &strings.Builder{}); err != nil {
		t.Fatalf("codegen without templ: %v", err)
	}
	if templCalls.Load() != 0 || sqlcCalls.Load() != 1 {
		t.Errorf("calls templ=%d sqlc=%d, want 0,1", templCalls.Load(), sqlcCalls.Load())
	}
}

func testSQLCAbsentSkipsCleanly(t *testing.T, templDir string) {
	t.Helper()
	var templCalls, sqlcCalls atomic.Int32
	proveTemplRun = func(context.Context, string) ([]byte, error) {
		templCalls.Add(1)
		return nil, nil
	}
	proveSQLCRun = func(context.Context, string) (bool, error) {
		sqlcCalls.Add(1)
		return false, nil
	}
	if err := proveCodegen(context.Background(), templDir, true, &strings.Builder{}); err != nil {
		t.Fatalf("codegen with sqlc absent: %v", err)
	}
	if templCalls.Load() != 1 || sqlcCalls.Load() != 1 {
		t.Errorf("calls templ=%d sqlc=%d, want 1,1", templCalls.Load(), sqlcCalls.Load())
	}
}
