package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"taskflow/internal/task"
	"time"
)

const columns = "id, title, description, status, priority, created_at, updated_at, version"

type scanner interface{ Scan(...any) error }

func scanTask(row scanner) (task.Task, error) {
	var s task.Snapshot
	var created, updated string
	if err := row.Scan(&s.ID, &s.Title, &s.Description, &s.Status, &s.Priority, &created, &updated, &s.Version); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, task.ErrNotFound
		}
		return nil, err
	}
	var err error
	if s.CreatedAt, err = time.Parse(time.RFC3339Nano, created); err != nil {
		return nil, err
	}
	if s.UpdatedAt, err = time.Parse(time.RFC3339Nano, updated); err != nil {
		return nil, err
	}
	return task.Restore(s)
}

func (r *Repository) Find(ctx context.Context, id task.TaskID) (task.Task, error) {
	return scanTask(r.db.QueryRowContext(ctx, "SELECT "+columns+" FROM tasks WHERE id = ?", id))
}

func (r *Repository) List(ctx context.Context) ([]task.Task, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT "+columns+" FROM tasks ORDER BY created_at DESC, id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]task.Task, 0)
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, t)
	}
	return result, rows.Err()
}

func (r *Repository) Update(ctx context.Context, t task.Task, version int64) error {
	result, err := r.db.ExecContext(ctx, `UPDATE tasks SET title=?, description=?, status=?, priority=?, updated_at=?, version=version+1 WHERE id=? AND version=?`, t.Title(), t.Description(), t.Status(), t.Priority(), t.UpdatedAt().Format(time.RFC3339Nano), t.ID(), version)
	if err != nil {
		return err
	}
	return r.checkAffected(ctx, result, t.ID())
}

func (r *Repository) Delete(ctx context.Context, id task.TaskID, version int64) error {
	result, err := r.db.ExecContext(ctx, "DELETE FROM tasks WHERE id=? AND version=?", id, version)
	if err != nil {
		return err
	}
	return r.checkAffected(ctx, result, id)
}

func (r *Repository) checkAffected(ctx context.Context, result sql.Result, id task.TaskID) error {
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	if _, err := r.Find(ctx, id); err != nil {
		return err
	}
	return task.ErrConflict
}

// Import inserts every task in one transaction, leaving the database untouched on error.
func (r *Repository) Import(ctx context.Context, tasks []task.Task) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, t := range tasks {
		var exists int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM tasks WHERE id=?", t.ID()).Scan(&exists); err != nil {
			return err
		}
		if exists != 0 {
			return fmt.Errorf("duplicate ID %s: %w", t.ID(), task.ErrConflict)
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO tasks ("+columns+") VALUES (?,?,?,?,?,?,?,?)", t.ID(), t.Title(), t.Description(), t.Status(), t.Priority(), t.CreatedAt().Format(time.RFC3339Nano), t.UpdatedAt().Format(time.RFC3339Nano), t.Version())
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}
