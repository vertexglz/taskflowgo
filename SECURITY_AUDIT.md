# Аудит безопасности TaskFlow (pentest + CVE-анализ)

Дата: 2026-11-30. Объект: репозиторий `taskflowgo` (Go, `net/http`, SQLite, встроенный фронтенд).

## Резюме

Зависимости уязвимостей не содержат: `govulncheck ./...` → **No vulnerabilities found**, `go mod verify` → все модули подтверждены. Однако в самом приложении найдены и исправлены **4 реальные уязвимости** (одна высокая, две средние, одна низкая) и одна проблема конфигурации. Ключевая — обход CSRF-защиты через DNS rebinding: злоумышленник мог читать и изменять все задачи, хотя сервер слушает только `127.0.0.1`.

## Методология

1. `govulncheck ./...` — база Go CVE по фактически используемым символам.
2. `go list -m all`, `go mod verify`, проверка версии SQLite, встроенной в `modernc.org/sqlite`.
3. `go test ./...`, `go vet ./...`, `go build ./cmd/taskflow`.
4. Живой пентест: локальный сервер на `127.0.0.1:18080`, запросы с подменёнными `Host`, `Origin`, `Sec-Fetch-Site` и злоумышленный JSON импорт.

## CVE / зависимости

| Проверка | Результат |
| --- | --- |
| `govulncheck ./...` | Уязвимостей нет |
| `modernc.org/sqlite v1.63.0` | Встроен SQLite **3.54.1** — новее исправлений CVE-2026-11822 / CVE-2026-11824 (FTS5, фикс в 3.53.2) и CVE-2026-119373/119374/119379 (фикс в 3.54.0). FTS5 и session-расширение приложением не используются |
| `uuid` (stdlib Go 1.27) | Генерация V4 через `crypto/rand` |
| `golang.org/x/sys v0.49.0`, `google/uuid v1.6.0` | Известных CVE нет; `google/uuid` нужен транзитивно (`modernc.org/libc`), `go mod tidy` изменений не внёс |
| `go.mod go 1.27.1`, установлен Go 1.27.4 | Актуальная версия, известных уязвимостей stderr-команды не показали |

## Найденные уязвимости и исправления

### 1. DNS rebinding → обход CSRF и кража данных (High, CWE-350 / CWE-352 / CWE-346)

**Было:** защита сравнивала `Origin` только с `r.Host`. При DNS rebindingе домен злоумышленника (`evil.example`) сначала отдаёт его страницу, затем резолвится в `127.0.0.1`. Браузер считает запросы **same-origin**, а `Origin` и `Host` оба равны `evil.example` — проверка проходила. Проверка `Sec-Fetch-Site` отклоняла только `cross-site`, а GET-запросы вообще не проверялись, поэтому страница злоумышленника читала `/api/tasks`.

**PoC (до исправления):**
```
GET  /api/tasks  Host: evil.example                         -> 200 + все задачи
POST /api/tasks  Host: evil.example  Origin: http://evil.example -> 201, задача создана
```

**Исправлено:** `internal/httpapi/hostpolicy.go` + `internal/httpapi/api.go`.
- `Host` проверяется **на каждом запросе**, включая GET, по списку разрешённых имён: `localhost`, `127.0.0.1`, `::1`, адрес из `-addr` и дополнительные имена из `-allowed-host`. IP-литералы разрешаются только при слушании на wildcard-адресе.
- `Origin` теперь должен быть явным `http(s)://host`, без userinfo/пути, из списка и **точно совпадать** с `Host`.
- `Sec-Fetch-Site` принимается только `same-origin`, `none` или отсутствующий (`same-site` теперь тоже отклоняется).

**После исправления:** оба PoC-запроса → `403 Forbidden`, легитимный POST с `Host: 127.0.0.1:18081` → `201`.

### 2. Неограниченная длина ID при импорте (Medium, CWE-20 / CWE-400)

**Было:** `NewTask()` и `Restore()` проверяли ID только на пустоту. Через `/api/import` (лимит 4 МиБ) можно было записать ID длиной 200 000 символов, который затем попадал в БД, JSON-ответы и HTML-атрибуты.

**PoC (до исправления):** импорт с `id = 'A' * 200000` → `201 {"imported":1}`.

**Исправлено:** `internal/task/model.go` — лимит `maxIDLength = 128`, ошибка `ErrInvalidTaskID`, проверка в `NewTask()` (через неё — и в `Restore()`), маппинг в `422` в `internal/httpapi/api.go`. После исправления тот же импорт → `422`.

### 3. Файлы базы доступны другим локальным пользователям (Medium, CWE-732)

**Было:** `os.MkdirAll(..., 0755)`, SQLite создавал `.db` с режимом по umask (обычно `0644`) — содержимое всех задач читалось другими аккаунтами; `-wal`/`-shm` тоже.

**Исправлено:** `internal/repository/sqlite/repository.go` — каталог создаётся с `0700`, файлы `*.db`, `*-wal`, `*-shm` переводятся в `0600` при открытии. Добавлен тест режимов (на Unix).

### 4. Недостаточный набор заголовков ответа (Low, CWE-693)

**Было:** CSP, `nosniff`, `Referrer-Policy`, `no-store` присутствовали; отсутствовали `X-Frame-Options`, COOP, CORP, `Permissions-Policy`, а CSP не запрещала `object/frame/worker` явно.

**Исправлено:** добавлены `X-Frame-Options: DENY`, `Cross-Origin-Opener-Policy: same-origin`, `Cross-Origin-Resource-Policy: same-origin`, `Permissions-Policy` с пустыми списками для камеры, микрофона, геолокации и т.д.; в CSP добавлены `object-src 'none'; frame-src 'none'; worker-src 'none'`. Тест `TestSecurityHeaders` проверяет наличие.

### 5. Слушание на не-loopback адресе без предупреждения (Configuration)

**Исправлено:** `cmd/taskflow/main.go` при `-addr` вне loopback пишет предупреждение, что аутентификации нет и доступ нужно ограничивать сетевыми средствами. Добавлен флаг `-allowed-host` для легитимных имён (например, LAN-имя или домен за reverse proxy).

## Что уже было сделано правильно

- Все SQL-запросы параметризованы (CWE-89 закрыт); разметка в JS экранируется через `esc()` (CWE-79); CSP с `script-src 'self'` и `base-uri 'none'`.
- `http.MaxBytesReader` (4 МиБ), `DisallowUnknownFields`, проверка отсутствия второго JSON-объекта.
- Optimistic locking: `UPDATE/DELETE ... WHERE id=? AND version=?`; импорт в одной транзакции с проверкой дубликатов ID.
- Таймауты сервера защищают от Slowloris: `ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout`.

## Изменённые файлы

- `internal/httpapi/hostpolicy.go` (новый) — политика Host/Origin.
- `internal/httpapi/api.go` — middleware, маппинг новой ошибки.
- `cmd/taskflow/main.go` — `-allowed-host`, предупреждение о не-loopback адресе.
- `internal/task/model.go` — лимит длины ID.
- `internal/repository/sqlite/repository.go` — права доступа к БД.
- `internal/httpapi/api_test.go`, `internal/task/model_test.go`, `internal/repository/sqlite/repository_test.go` — регрессионные тесты.
- `README.md`, `SECURITY_AUDIT.md` — документация.

## Проверка после исправлений

```
go test ./...      # ok
go vet ./...       # без замечаний
go build ./...     # ok
govulncheck ./...  # No vulnerabilities found
go mod verify      # all modules verified
```

Живой пентест после сборки: rebound GET/POST → `403`; легитимный POST → `201`; импорт с ID 200 000 символов → `422`; все новые заголовки присутствуют.

## Ограничения и рекомендации

- Приложение по дизайну без авторизации. Если нужен доступ не с loopback — используйте reverse proxy с TLS/авторизацией, фаервол и `-allowed-host` с именем хоста.
- Защита от CSRF опирается на современные браузеры (`Origin`, `Sec-Fetch-Site`). Локальные небраузерные клиенты (curl, скрипты) считаются доверенными: они всё равно имеют доступ к файлу БД.
- Добавьте `govulncheck ./...` и `go test ./...` в CI, чтобы новые CVE в зависимостях обнаруживались автоматически.
- `node --check internal/httpapi/web/app.js` не запускался: Node.js в среде отсутствует; JS не менялся.
