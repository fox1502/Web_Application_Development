# go-pr4-device-registry

Практична робота №4 — «Побудова REST API з використанням маршрутизатора Chi».


## Мета роботи

Опанувати принципи проєктування REST API із правильною семантикою HTTP-методів, ідемпотентністю та кодами стану, попрацювати з маршрутизатором `go-chi/chi/v5` (суб-роутери `r.Route`, параметри шляху `chi.URLParam`), організувати код за шарами `domain` / `repository` / `handler`, реалізувати потокобезпечне сховище на `sync.RWMutex`, підключити Middleware (логування, Panic Recovery, CORS), а також додати фільтрацію списку через query-параметри та єдиний формат помилок.

## Структура проєкту

```
device-registry/
├── go.mod
├── main.go
├── README.md
├── internal/
│   ├── domain/
│   │   └── device.go
│   ├── repository/
│   │   └── repository.go
│   ├── handler/
│   │   ├── device_handler.go
│   │   ├── device_handler_test.go
│   │   └── response.go
│   └── middleware/
│       ├── middleware.go
│       └── middleware_test.go
└── screenshots/
```

## Що реалізовано

- **Рівень 1. Структура, сховище на RWMutex, читання та створення.** Модель `Device` описана в `internal/domain` з JSON-тегами (`id`, `name`, `ip_address`, `type`, `status`, `updated_at`). У `internal/repository` оголошено інтерфейс `DeviceRepository` та його реалізацію `MemoryDeviceRepository` на базі `map[string]domain.Device`. Читання (`GetAll`, `GetByID`) працює під `RLock()`, запис (`Create`) — під `Lock()`. Головний роутер `chi.NewRouter()`, група маршрутів `/api/v1/devices` змонтована через `r.Route`. Ендпоінти `GET /`, `POST /` та `GET /{id}`, де `id` береться через `chi.URLParam(r, "id")`. При створенні перевіряються обов'язкові поля `name`, `ip_address`, `type`, генерується ID виду `dev-001` і повертається `201 Created`.
- **Рівень 2. Повний CRUD та логування.** До репозиторію додані `Update(id, device) bool` та `Delete(id) bool` (обидва під `Lock()`). `PUT /{id}` повністю замінює пристрій, виставляє `updated_at = time.Now()` та повертає `200 OK`; `DELETE /{id}` повертає `204 No Content` без тіла. Для неіснуючого ID обидва повертають `404`. Власний Middleware `Logger` виводить у консоль метод, шлях (разом із query), статус, тривалість і адресу клієнта, а `middleware.RealIP` з Chi підставляє реальну IP із заголовків проксі.
- **Рівень 3. Фільтрація, єдиний формат помилок, захисні Middleware.** `GET /api/v1/devices` приймає `?status=` та `?type=`, критерії передаються в репозиторій у структурі `DeviceFilter`, повертаються лише пристрої, що підходять під усі задані параметри (без параметрів — весь список, відсортований за ID). Усі помилки (невалідний JSON, порожнє тіло, відсутні поля, неправильна IP-адреса чи статус, `404`, `405`, `500`) віддаються в одному форматі `{error, message, status, timestamp}` із `Content-Type: application/json`. Middleware `Recoverer` через `defer` + `recover()` перехоплює паніку, логує стек викликів і повертає клієнту стандартну `500`, сервер при цьому продовжує працювати. Middleware `CORS` виставляє `Access-Control-Allow-*` заголовки та одразу відповідає `204` на preflight-запити `OPTIONS`.

Додатково: сервер завершується плавно (`srv.Shutdown`) після `Ctrl+C`, а для демонстрації Panic Recovery є службовий маршрут `GET /api/v1/debug/panic`.

## Ендпоінти

| Метод | Шлях | Дія | Успіх | Помилки |
|---|---|---|---|---|
| GET | `/api/v1/devices` | список пристроїв, фільтри `?status=` `?type=` | 200 | — |
| POST | `/api/v1/devices` | створити пристрій | 201 | 400 |
| GET | `/api/v1/devices/{id}` | отримати пристрій | 200 | 404 |
| PUT | `/api/v1/devices/{id}` | замінити пристрій | 200 | 400, 404 |
| DELETE | `/api/v1/devices/{id}` | видалити пристрій | 204 | 404 |
| GET | `/api/v1/debug/panic` | викликає паніку (тільки для демонстрації) | — | 500 |

Формат помилки:

```json
{
  "error": "Resource Not Found",
  "message": "Device with ID 'unknown-device' does not exist in registry",
  "status": 404,
  "timestamp": "2026-12-02T18:45:15Z"
}
```

## Вимоги

- Go 1.22 або новіший
- Visual Studio Code з розширенням Go
- `curl` (у PowerShell краще викликати `curl.exe`) або будь-який HTTP-клієнт

## Запуск

Встановлення залежностей і запуск сервера (термінал 1):

```
go mod tidy
go run .
```

Запуск із детектором стану гонитви:

```
go run -race .
```

Запуск тестів:

```
go test -race ./...
```

Для завершення роботи сервера натисніть `Ctrl+C`.

## Перевірка через curl

Створення пристрою:

```
curl -i -X POST http://localhost:8080/api/v1/devices -H "Content-Type: application/json" -d "{\"name\":\"Main Thermal Sensor\",\"ip_address\":\"192.168.1.50\",\"type\":\"sensor\",\"status\":\"online\"}"
```

Список, фільтрація, читання за ID:

```
curl -i http://localhost:8080/api/v1/devices
curl -i "http://localhost:8080/api/v1/devices?status=online&type=sensor"
curl -i http://localhost:8080/api/v1/devices/dev-001
curl -i http://localhost:8080/api/v1/devices/unknown-device
```

Оновлення та видалення:

```
curl -i -X PUT http://localhost:8080/api/v1/devices/dev-001 -H "Content-Type: application/json" -d "{\"name\":\"Main Thermal Sensor\",\"ip_address\":\"192.168.1.51\",\"type\":\"sensor\",\"status\":\"offline\"}"
curl -i -X DELETE http://localhost:8080/api/v1/devices/dev-001
curl -i http://localhost:8080/api/v1/devices/dev-001
```

Помилки валідації та Panic Recovery:

```
curl -i -X POST http://localhost:8080/api/v1/devices -H "Content-Type: application/json" -d "{\"name\":\"no ip\"}"
curl -i -X POST http://localhost:8080/api/v1/devices -H "Content-Type: application/json" -d "{oops"
curl -i http://localhost:8080/api/v1/debug/panic
curl -i -X OPTIONS http://localhost:8080/api/v1/devices
```

## Результат

### Сервер: запуск із `go run -race .`

![server](screenshots/01-server-start.png)

### Створення пристроїв (`201 Created`) та отримання списку

![create](screenshots/02-create-and-list.png)

### Фільтрація за `status` та `type`

![filter](screenshots/03-filter.png)

### Повний життєвий цикл: Create → Read → Update → Delete → Read (`404`)

![lifecycle](screenshots/04-lifecycle.png)

### Помилки у стандартному форматі (`400`, `404`)

![errors](screenshots/05-errors.png)

### Panic Recovery та CORS

![panic-cors](screenshots/06-panic-cors.png)

### Лог сервера та тести з `-race`

![logs](screenshots/07-server-log-and-tests.png)
