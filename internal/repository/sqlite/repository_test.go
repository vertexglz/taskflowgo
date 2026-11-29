package sqlite

import (
	"context"
	"errors"
	"path/filepath"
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
