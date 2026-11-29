package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"taskflow/internal/idgen"
	"taskflow/internal/repository/sqlite"
	"taskflow/internal/service"
	"taskflow/internal/task"
	"testing"
)

func testAPI(t *testing.T) http.Handler {
	t.Helper()
	r, err := sqlite.NewRepository(context.Background(), filepath.Join(t.TempDir(), "nested", "tasks.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	return New(service.NewTaskService(idgen.UUIDGenerator{}, r))
}

func request(t *testing.T, h http.Handler, method, path string, body any, want int) *httptest.ResponseRecorder {
	t.Helper()
	var b []byte
	if body != nil {
		var err error
		b, err = json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	r := httptest.NewRequest(method, path, bytes.NewReader(b))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != want {
		t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, want, w.Body.String())
	}
	return w
}

func created(t *testing.T, h http.Handler) task.Snapshot {
	t.Helper()
	w := request(t, h, "POST", "/api/tasks", map[string]string{"title": "  Изучить Go  ", "description": "Написать HTTP API", "priority": "high"}, 201)
	var s task.Snapshot
	if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	if s.Title != "Изучить Go" || s.Status != task.StatusTodo || s.Version != 1 {
		t.Fatalf("unexpected task: %+v", s)
	}
	return s
}

func edit(s task.Snapshot, status task.TaskStatus) service.Edit {
	return service.Edit{Title: s.Title, Description: s.Description, Priority: s.Priority, Status: status, Version: s.Version}
}

func TestTaskLifecycle(t *testing.T) {
	h := testAPI(t)
	s := created(t, h)
	path := "/api/tasks/" + string(s.ID)
	request(t, h, "GET", path, nil, 200)
	request(t, h, "PUT", path, edit(s, task.StatusDone), 422)
	w := request(t, h, "PUT", path, edit(s, task.StatusInProgress), 200)
	var next task.Snapshot
	_ = json.Unmarshal(w.Body.Bytes(), &next)
	if next.Version != 2 || next.Status != task.StatusInProgress || !next.CreatedAt.Equal(s.CreatedAt) {
		t.Fatalf("unexpected update: %+v", next)
	}
	request(t, h, "PUT", path, edit(s, task.StatusInProgress), 409)
	request(t, h, "DELETE", path+"?version=1", nil, 409)
	request(t, h, "PUT", path, edit(next, task.StatusDone), 200)
	request(t, h, "DELETE", path+"?version=3", nil, 204)
	request(t, h, "GET", path, nil, 404)
	w = request(t, h, "GET", "/api/tasks", nil, 200)
	if strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatalf("expected empty list, got %s", w.Body.String())
	}
}

func TestInvalidEditDoesNotPartiallySave(t *testing.T) {
	h := testAPI(t)
	s := created(t, h)
	path := "/api/tasks/" + string(s.ID)
	e := edit(s, s.Status)
	e.Title = "Changed title"
	e.Priority = "urgent"
	request(t, h, "PUT", path, e, 422)
	w := request(t, h, "GET", path, nil, 200)
	var got task.Snapshot
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if got.Title != s.Title || got.Version != s.Version {
		t.Fatalf("invalid edit persisted: %+v", got)
	}
}

func TestConcurrentEditsHaveOneWinner(t *testing.T) {
	h := testAPI(t)
	s := created(t, h)
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			body, _ := json.Marshal(edit(s, task.StatusInProgress))
			r := httptest.NewRequest("PUT", "/api/tasks/"+string(s.ID), bytes.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			codes <- w.Code
		}()
	}
	wg.Wait()
	close(codes)
	counts := map[int]int{}
	for code := range codes {
		counts[code]++
	}
	if counts[200] != 1 || counts[409] != 1 {
		t.Fatalf("expected one success and one conflict: %v", counts)
	}
}

func TestBackupRoundTripAndAtomicImport(t *testing.T) {
	source := testAPI(t)
	s := created(t, source)
	w := request(t, source, "GET", "/api/export", nil, 200)
	var b backup
	if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil {
		t.Fatal(err)
	}
	dest := testAPI(t)
	request(t, dest, "POST", "/api/import", b, 201)
	w = request(t, dest, "GET", "/api/tasks/"+string(s.ID), nil, 200)
	var restored task.Snapshot
	_ = json.Unmarshal(w.Body.Bytes(), &restored)
	if restored != s {
		t.Fatalf("backup changed task: %+v vs %+v", restored, s)
	}
	newTask := s
	newTask.ID = "new-task"
	b.Tasks = []task.Snapshot{newTask, s}
	request(t, dest, "POST", "/api/import", b, 409)
	request(t, dest, "GET", "/api/tasks/new-task", nil, 404)
	b.Tasks = []task.Snapshot{newTask, newTask}
	request(t, dest, "POST", "/api/import", b, 409)
	request(t, dest, "GET", "/api/tasks/new-task", nil, 404)
	newTask.Status = "unknown"
	b.Tasks = []task.Snapshot{newTask}
	request(t, dest, "POST", "/api/import", b, 422)
	request(t, dest, "POST", "/api/import", map[string]any{"schema_version": 2, "tasks": []any{}}, 422)
}

func TestRequestValidationAndOrigin(t *testing.T) {
	h := testAPI(t)
	for _, body := range []string{`{"title":"x","extra":1}`, `{"title":"x"} {}`, `{`, `null`, `{"title":"   "}`, fmt.Sprintf(`{"title":%q}`, strings.Repeat("я", 201))} {
		r := httptest.NewRequest("POST", "/api/tasks", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code < 400 || w.Code >= 500 {
			t.Errorf("body %q: got %d", body, w.Code)
		}
	}
	r := httptest.NewRequest("POST", "/api/tasks", strings.NewReader(`{"title":"x"}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://other.example")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Errorf("cross origin: got %d", w.Code)
	}
	r = httptest.NewRequest("POST", "/api/tasks", strings.NewReader(`{"title":"x"}`))
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 415 {
		t.Errorf("content type: got %d", w.Code)
	}
	request(t, h, "GET", "/api/unknown", nil, 404)
	request(t, h, "DELETE", "/api/tasks/missing", nil, 422)
}

func TestEmbeddedFrontend(t *testing.T) {
	h := testAPI(t)
	for _, path := range []string{"/", "/app.js", "/styles.css", "/favicon.svg"} {
		w := request(t, h, "GET", path, nil, 200)
		if w.Body.Len() == 0 || w.Header().Get("Content-Security-Policy") == "" {
			t.Fatalf("missing content or security headers at %s", path)
		}
	}
}
