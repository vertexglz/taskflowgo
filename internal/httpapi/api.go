package httpapi

import (
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"strconv"
	"taskflow/internal/service"
	"taskflow/internal/task"
)

//go:embed web/*
var assets embed.FS

type API struct {
	service *service.TaskService
	policy  hostPolicy
}
type backup struct {
	SchemaVersion int             `json:"schema_version"`
	Tasks         []task.Snapshot `json:"tasks"`
}

func New(s *service.TaskService, cfg Config) http.Handler {
	a := &API{s, newHostPolicy(cfg)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/tasks", a.list)
	mux.HandleFunc("POST /api/tasks", a.create)
	mux.HandleFunc("GET /api/tasks/{id}", a.find)
	mux.HandleFunc("PUT /api/tasks/{id}", a.update)
	mux.HandleFunc("DELETE /api/tasks/{id}", a.delete)
	mux.HandleFunc("GET /api/export", a.export)
	mux.HandleFunc("POST /api/import", a.importTasks)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		if err := s.Health(r.Context()); err != nil {
			respond(w, 503, map[string]string{"error": "Хранилище недоступно"})
			return
		}
		respond(w, 200, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		respond(w, 404, map[string]string{"error": "Маршрут не найден"})
	})
	web, _ := fs.Sub(assets, "web")
	files := http.FileServer(http.FS(web))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			respond(w, 405, map[string]string{"error": "Метод не поддерживается"})
			return
		}
		files.ServeHTTP(w, r)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; object-src 'none'; frame-src 'none'; worker-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("Permissions-Policy", "accelerometer=(), autoplay=(), camera=(), display-capture=(), encrypted-media=(), fullscreen=(), geolocation=(), gyroscope=(), magnetometer=(), microphone=(), midi=(), payment=(), picture-in-picture=(), publickey-credentials-get=(), screen-wake-lock=(), usb=(), xr-spatial-tracking=()")
		w.Header().Set("Cache-Control", "no-store")
		denied := map[string]string{"error": "Запрос с другого сайта запрещён"}
		// Check Host on every request: a rebound domain is same-origin from the
		// browser's point of view, so the old Origin-vs-Host comparison was
		// trivially satisfied by the attacker and GET data leaked freely.
		if !a.policy.allows(r.Host) {
			respond(w, 403, denied)
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			if origin := r.Header.Get("Origin"); origin != "" && !a.policy.validOrigin(origin, r.Host) {
				respond(w, 403, denied)
				return
			}
			switch r.Header.Get("Sec-Fetch-Site") {
			case "", "same-origin", "none":
			default:
				respond(w, 403, denied)
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if value != nil {
		_ = json.NewEncoder(w).Encode(value)
	}
}

func decode(w http.ResponseWriter, r *http.Request, value any) bool {
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if media != "application/json" {
		respond(w, 415, map[string]string{"error": "Ожидается Content-Type: application/json"})
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	err := d.Decode(value)
	if err == nil {
		var extra any
		if d.Decode(&extra) != io.EOF {
			err = errors.New("extra JSON")
		}
	}
	if err != nil {
		respond(w, 400, map[string]string{"error": "Некорректный JSON, неизвестные поля или файл больше 4 МБ"})
		return false
	}
	return true
}

func fail(w http.ResponseWriter, err error) {
	status, message := 422, "Некорректные данные задачи"
	switch {
	case errors.Is(err, task.ErrNotFound):
		status, message = 404, "Задача не найдена"
	case errors.Is(err, task.ErrConflict):
		status, message = 409, "Задача уже изменена. Черновик сохранён. Закройте редактор, обновите данные и сравните изменения."
	case errors.Is(err, task.ErrEmptyTaskTitle):
		message = "Введите название задачи"
	case errors.Is(err, task.ErrTitleTooLong):
		message = "Название должно содержать не больше 200 символов"
	case errors.Is(err, task.ErrDescriptionTooLong):
		message = "Описание должно содержать не больше 500 символов"
	case errors.Is(err, task.ErrInvalidTaskPriority):
		message = "Выберите корректный приоритет"
	case errors.Is(err, task.ErrInvalidStatusTransition):
		message = "Этот переход статуса недоступен"
	case errors.Is(err, task.ErrInvalidVersion):
		message = "Укажите актуальную версию задачи"
	case errors.Is(err, task.ErrEmptyTaskID), errors.Is(err, task.ErrInvalidTaskID), errors.Is(err, task.ErrInvalidSnapshot):
		message = "Файл содержит некорректную задачу"
	default:
		status, message = 500, "Не удалось выполнить операцию. Попробуйте ещё раз."
		log.Printf("API: %v", err)
	}
	respond(w, status, map[string]string{"error": message})
}

func snapshots(tasks []task.Task) []task.Snapshot {
	result := make([]task.Snapshot, 0, len(tasks))
	for _, t := range tasks {
		result = append(result, task.SnapshotOf(t))
	}
	return result
}

func (a *API) list(w http.ResponseWriter, r *http.Request) {
	tasks, err := a.service.List(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	respond(w, 200, snapshots(tasks))
}
func (a *API) find(w http.ResponseWriter, r *http.Request) {
	t, err := a.service.Find(r.Context(), task.TaskID(r.PathValue("id")))
	if err != nil {
		fail(w, err)
		return
	}
	respond(w, 200, task.SnapshotOf(t))
}
func (a *API) create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title       string            `json:"title"`
		Description string            `json:"description"`
		Priority    task.TaskPriority `json:"priority"`
	}
	if !decode(w, r, &body) {
		return
	}
	t, err := a.service.CreateTask(r.Context(), body.Title, body.Description, body.Priority)
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Location", "/api/tasks/"+string(t.ID()))
	respond(w, 201, task.SnapshotOf(t))
}
func (a *API) update(w http.ResponseWriter, r *http.Request) {
	var body service.Edit
	if !decode(w, r, &body) {
		return
	}
	t, err := a.service.Update(r.Context(), task.TaskID(r.PathValue("id")), body)
	if err != nil {
		fail(w, err)
		return
	}
	respond(w, 200, task.SnapshotOf(t))
}
func (a *API) delete(w http.ResponseWriter, r *http.Request) {
	v, _ := strconv.ParseInt(r.URL.Query().Get("version"), 10, 64)
	if err := a.service.Delete(r.Context(), task.TaskID(r.PathValue("id")), v); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(204)
}
func (a *API) export(w http.ResponseWriter, r *http.Request) {
	tasks, err := a.service.List(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="taskflow-backup.json"`)
	respond(w, 200, backup{1, snapshots(tasks)})
}
func (a *API) importTasks(w http.ResponseWriter, r *http.Request) {
	var body backup
	if !decode(w, r, &body) {
		return
	}
	if body.SchemaVersion != 1 || body.Tasks == nil || len(body.Tasks) > 5000 {
		respond(w, 422, map[string]string{"error": "Ожидается экспорт TaskFlow версии 1, до 5000 задач"})
		return
	}
	if err := a.service.Import(r.Context(), body.Tasks); err != nil {
		fail(w, err)
		return
	}
	respond(w, 201, map[string]int{"imported": len(body.Tasks)})
}
