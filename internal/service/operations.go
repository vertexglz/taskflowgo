package service

import (
	"context"
	"taskflow/internal/task"
)

type Edit struct {
	Title       string            `json:"title"`
	Description string            `json:"description"`
	Priority    task.TaskPriority `json:"priority"`
	Status      task.TaskStatus   `json:"status"`
	Version     int64             `json:"version"`
}

func (s *TaskService) List(ctx context.Context) ([]task.Task, error) { return s.repository.List(ctx) }
func (s *TaskService) Find(ctx context.Context, id task.TaskID) (task.Task, error) {
	return s.repository.Find(ctx, id)
}

func (s *TaskService) Health(ctx context.Context) error { return s.repository.Ping(ctx) }

func (s *TaskService) Update(ctx context.Context, id task.TaskID, edit Edit) (task.Task, error) {
	if edit.Version < 1 || edit.Version > task.MaxVersion {
		return nil, task.ErrInvalidVersion
	}
	t, err := s.repository.Find(ctx, id)
	if err != nil {
		return nil, err
	}
	if t.Version() != edit.Version {
		return nil, task.ErrConflict
	}
	if err := t.UpdateTitle(edit.Title); err != nil {
		return nil, err
	}
	if err := t.UpdateDescription(edit.Description); err != nil {
		return nil, err
	}
	if err := t.UpdatePriority(edit.Priority); err != nil {
		return nil, err
	}
	if edit.Status != t.Status() {
		switch edit.Status {
		case task.StatusInProgress:
			err = t.Start()
		case task.StatusDone:
			err = t.Complete()
		case task.StatusCancelled:
			err = t.Cancel()
		default:
			err = task.ErrInvalidStatusTransition
		}
		if err != nil {
			return nil, err
		}
	}
	if err := s.repository.Update(ctx, t, edit.Version); err != nil {
		return nil, err
	}
	// Return this write's version, even if another client immediately updates again.
	snapshot := task.SnapshotOf(t)
	snapshot.Version++
	return task.Restore(snapshot)
}

func (s *TaskService) Delete(ctx context.Context, id task.TaskID, version int64) error {
	if version < 1 || version > task.MaxVersion {
		return task.ErrInvalidVersion
	}
	return s.repository.Delete(ctx, id, version)
}

func (s *TaskService) Import(ctx context.Context, snapshots []task.Snapshot) error {
	tasks := make([]task.Task, 0, len(snapshots))
	for _, snapshot := range snapshots {
		t, err := task.Restore(snapshot)
		if err != nil {
			return err
		}
		tasks = append(tasks, t)
	}
	return s.repository.Import(ctx, tasks)
}
