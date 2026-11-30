package sqlite

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"taskflow/internal/task"
	"testing"
)

func TestPersistenceAcrossReopen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "tasks.db")
	r, err := NewRepository(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	v, err := task.NewTask("test-id", "Сохранить задачу", "Проверить перезапуск", task.PriorityMedium)
	if err != nil {
		t.Fatal(err)
	}
	if err = r.Save(ctx, v); err != nil {
		t.Fatal(err)
	}
	if err = v.Start(); err != nil {
		t.Fatal(err)
	}
	if err = r.Update(ctx, v, 1); err != nil {
		t.Fatal(err)
	}
	if err = r.Close(); err != nil {
		t.Fatal(err)
	}
	r, err = NewRepository(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	got, err := r.Find(ctx, v.ID())
	if err != nil {
		t.Fatal(err)
	}
	if got.Status() != task.StatusInProgress || got.Version() != 2 || got.Title() != v.Title() {
		t.Fatalf("unexpected restored task: %+v", task.SnapshotOf(got))
	}
	if err = r.Update(ctx, v, 1); !errors.Is(err, task.ErrConflict) {
		t.Fatalf("stale update: %v", err)
	}
	if err = r.Delete(ctx, "missing", 1); !errors.Is(err, task.ErrNotFound) {
		t.Fatalf("missing delete: %v", err)
	}
}

func TestDatabasePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX mode bits are not meaningful on Windows")
	}
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "private")
	path := filepath.Join(dir, "tasks.db")
	r, err := NewRepository(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for _, p := range []string{dir, path, path + "-wal", path + "-shm"} {
		info, err := os.Stat(p)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got&0077 != 0 {
			t.Errorf("%s permissions = %o, want private (0600/0700)", p, got)
		}
	}
}
