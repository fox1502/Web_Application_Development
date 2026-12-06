# incident-tracker

Практична робота №5 — «Розробка REST-сервісу на базі фреймворку Gin та СУБД PostgreSQL».

Виконала: Бецанич Тетяна, група КН-41.

## Мета роботи

Опанувати розробку вебсервісів на фреймворку Gin та роботу з `gin.Context`, застосувати декларативну валідацію DTO через теги `binding`, підключити PostgreSQL через ORM GORM з автоматичною міграцією таблиць, захистити паролі хешуванням `bcrypt`, реалізувати випуск підписаних JWT-токенів (`golang-jwt/jwt/v5`), закрити приватні маршрути кастомним JWT Middleware та згенерувати інтерактивну документацію API через Swagger UI (`swaggo/swag`). Предметна область — Incident Tracker API, сервіс обліку технічних інцидентів.

## Структура проєкту

```
incident-tracker/
├── docs/                  # згенерована Swagger-документація
├── dto/                   # структури запитів та відповідей
├── handler/               # HTTP-обробники
├── middleware/            # перевірка JWT
├── models/                # моделі GORM (User, Incident)
├── screenshots/
├── docker-compose.yml
├── go.mod
├── go.sum
├── main.go
└── README.md
```

## Що реалізовано

- **Підключення до PostgreSQL та міграція.** Сервіс підключається до бази через GORM (`gorm.io/driver/postgres`), перевіряє з'єднання через `Ping()` і виконує `AutoMigrate` для таблиць `users` та `incidents`. Параметри підключення беруться зі змінних середовища (`DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME`, `JWT_SECRET`), а за їх відсутності використовуються значення за замовчуванням для локальної розробки.
- **Реєстрація та вхід.** `POST /auth/register` створює користувача (`201 Created`), пароль зберігається у вигляді хешу `bcrypt`, а поле з хешем приховане від JSON-відповіді (`json:"-"`). `POST /auth/login` перевіряє пароль через `bcrypt.CompareHashAndPassword` і повертає підписаний JWT-токен із терміном дії 24 години (`200 OK`), а при неправильних даних — `401 Unauthorized`.
- **Робота з інцидентами.** Створення, перегляд списку та окремого інциденту, зміна статусу і видалення. Новий інцидент отримує статус `open`, а в записі зберігається `user_id` автора.
- **Авторизація через JWT.** Перегляд інцидентів (`GET`) відкритий для всіх, а створення, зміна статусу та видалення захищені Middleware `AuthMiddleware`. Токен передається в заголовку `Authorization: Bearer <token>`. Запит без токена або з недійсним токеном повертає `401 Unauthorized`.
- **Валідація.** Некоректні дані повертають `400 Bad Request` у форматі `{"error": "Validation failed", "details": [{"field": ..., "message": ...}]}`. Правила описані тегами `binding`: `title` та `description` обов'язкові, `priority` має бути одним із `low`, `medium`, `high`, `critical`, а `status` при зміні — одним із `open`, `in_progress`, `resolved`, `closed`.
- **Swagger.** Документація генерується з коментарів до `main.go` та хендлерів і доступна в браузері. Для захищених маршрутів у Swagger UI є кнопка **Authorize** (схема `BearerAuth`).

## Ендпоінти

| Метод | Шлях | Дія | Доступ | Успіх |
|---|---|---|---|---|
| POST | `/api/v1/auth/register` | реєстрація користувача | публічний | 201 |
| POST | `/api/v1/auth/login` | вхід, отримання JWT | публічний | 200 |
| GET | `/api/v1/incidents` | список інцидентів | публічний | 200 |
| GET | `/api/v1/incidents/{id}` | інцидент за ID | публічний | 200 |
| POST | `/api/v1/incidents` | створити інцидент | JWT | 201 |
| PATCH | `/api/v1/incidents/{id}/status` | змінити статус | JWT | 200 |
| DELETE | `/api/v1/incidents/{id}` | видалити інцидент | JWT | 204 |

Типові помилки: `400` (валідація), `401` (немає або недійсний токен), `404` (інцидент не знайдено).

## Вимоги

- Go 1.22 або новіший
- Docker (для запуску PostgreSQL) або власний сервер PostgreSQL
- Visual Studio Code з розширенням Go
- `curl` (у PowerShell потрібно викликати `curl.exe`)

## Запуск

Запуск бази даних і сервера:

```
docker compose up -d
go mod tidy
go run .
```

За потреби параметри підключення можна задати змінними середовища (PowerShell):

```
$env:DB_PASSWORD = "<пароль>"
$env:JWT_SECRET = "<секрет>"
go run .
```

Після запуску Swagger UI доступний за адресою http://localhost:8080/swagger/index.html.

Для завершення роботи сервера натисніть `Ctrl+C`.

## Перевірка через curl

У PowerShell тіло запиту береться в одинарні лапки.

Реєстрація та вхід:

```
curl.exe -i -X POST http://localhost:8080/api/v1/auth/register -H "Content-Type: application/json" -d '{"email":"test@example.com","password":"123456"}'
curl.exe -i -X POST http://localhost:8080/api/v1/auth/login -H "Content-Type: application/json" -d '{"email":"test@example.com","password":"123456"}'
```

Токен із відповіді зберігається у змінну:

```
$t = "<токен із відповіді>"
```

Життєвий цикл інциденту:

```
curl.exe -i -X POST http://localhost:8080/api/v1/incidents -H "Content-Type: application/json" -H "Authorization: Bearer $t" -d '{"title":"Server down","description":"No response","priority":"high"}'
curl.exe -i -X PATCH http://localhost:8080/api/v1/incidents/3/status -H "Content-Type: application/json" -H "Authorization: Bearer $t" -d '{"status":"in_progress"}'
curl.exe -i -X DELETE http://localhost:8080/api/v1/incidents/3 -H "Authorization: Bearer $t"
curl.exe -i http://localhost:8080/api/v1/incidents/3
```

Перевірка захисту та валідації:

```
curl.exe -i -X POST http://localhost:8080/api/v1/incidents -H "Content-Type: application/json" -d '{"title":"Server down","description":"No response","priority":"high"}'
curl.exe -i -X POST http://localhost:8080/api/v1/incidents -H "Content-Type: application/json" -H "Authorization: Bearer $t" -d '{"title":"Server down","description":"No response","priority":"urgent"}'
curl.exe -i -X POST http://localhost:8080/api/v1/incidents -H "Content-Type: application/json" -H "Authorization: Bearer $t" -d '{"title":"","priority":"low"}'
```

## Результат

### Реєстрація користувача та вхід (`201 Created`, `200 OK`)

JWT-токен у відповіді на скриншоті приховано.

![register-login](screenshots/01-register-login.png)

### Запуск сервера: підключення до PostgreSQL, автоміграція, список роутів

![server-start](screenshots/07-server-start.png)

### Життєвий цикл інциденту: Create → Update → Delete → Read (`404`)

![lifecycle](screenshots/02-incident-lifecycle.png)

### Захист маршруту без токена (`401`) та валідація поля `priority` (`400`)

![401-400](screenshots/03-401-and-400-priority.png)

### Валідація обов'язкових полів (`400`)

![required](screenshots/04-400-required-fields.png)

### Swagger UI: перевірка захищеного маршруту без авторизації

![swagger](screenshots/05-swagger.png)

### Swagger UI: авторизація через Authorize та створення інциденту (`201 Created`)

У полі Authorize вводиться `Bearer <токен>`; сам токен на скриншоті приховано.

![swagger-authorized](screenshots/06-swagger-authorize-201.png)

> **Примітка.** Після видалення інциденту його ID повторно не видається, тому в наступних запитах використовується новий ID, отриманий у відповіді на `POST`.
