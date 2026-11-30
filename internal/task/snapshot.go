package task

import "time"

// MaxVersion is the largest integer represented exactly by browser JSON numbers.
const MaxVersion int64 = 1<<53 - 1

// Snapshot is the persisted and JSON representation of a Task.
type Snapshot struct {
	ID          TaskID       `json:"id"`
	Title       string       `json:"title"`
	Description string       `json:"description"`
	Status      TaskStatus   `json:"status"`
	Priority    TaskPriority `json:"priority"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
	Version     int64        `json:"version"`
}

func (t task) Version() int64 { return t.version }

// Keep timestamps ordered when a backup comes from a machine with a faster clock.
func (t *task) touch() {
	now := time.Now()
	if now.After(t.updatedAt) {
		t.updatedAt = now
	}
}

func SnapshotOf(t Task) Snapshot {
	return Snapshot{
		ID:          t.ID(),
		Title:       t.Title(),
		Description: t.Description(),
		Status:      t.Status(),
		Priority:    t.Priority(),
		CreatedAt:   t.CreatedAt(),
		UpdatedAt:   t.UpdatedAt(),
		Version:     t.Version(),
	}
}

// Restore validates stored data without replaying transitions or changing timestamps.
func Restore(s Snapshot) (Task, error) {
	t, err := NewTask(s.ID, s.Title, s.Description, s.Priority)
	if err != nil {
		return nil, err
	}
	if s.Version < 1 || s.Version > MaxVersion {
		return nil, ErrInvalidVersion
	}
	if s.CreatedAt.IsZero() || s.UpdatedAt.Before(s.CreatedAt) {
		return nil, ErrInvalidSnapshot
	}
	switch s.Status {
	case StatusTodo, StatusInProgress, StatusDone, StatusCancelled:
	default:
		return nil, ErrInvalidSnapshot
	}
	// NewTask has already normalized the title and ID; do not put raw snapshot
	// values back, otherwise a backup could bypass the model rules.
	v := t.(*task)
	v.status, v.createdAt, v.updatedAt, v.version = s.Status, s.CreatedAt, s.UpdatedAt, s.Version
	return v, nil
}
