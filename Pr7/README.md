# media-service

Практична робота №7 — «Реалізація міжсервісної взаємодії за протоколом gRPC».


## Мета роботи

Опанувати концепцію віддаленого виклику процедур (RPC) та відмінності gRPC від REST, мову опису інтерфейсів Protocol Buffers (proto3), кодогенерацію `protoc` із плагінами `protoc-gen-go` та `protoc-gen-go-grpc`, реалізацію серверних інтерфейсів для Unary-запитів і потокових відповідей (Server Streaming RPC), а також наскрізні перехоплювачі (Interceptors) для автентифікації клієнтів через gRPC Metadata та вимірювання затримок. Предметна область — Media Processing Service, внутрішній мікросервіс обробки та конвертації медіафайлів (сама обробка імітується покроковою зміною станів за таймером).

## Структура проєкту

```
media-service/
├── cmd/
│   ├── client/
│   │   └── main.go        # консольний клієнт: Metadata, обробка помилок, читання потоку
│   └── server/
│       └── main.go        # gRPC-сервер, сховище завдань, Unary/Stream Interceptor
├── proto/
│   ├── media.proto        # контракт сервісу
│   ├── media.pb.go        # згенеровано protoc-gen-go
│   └── media_grpc.pb.go   # згенеровано protoc-gen-go-grpc
├── docs/                  # текстові версії виводу, відповіді на контрольні питання
├── screenshots/
├── go.mod
├── go.sum
└── README.md
```

## Що реалізовано

- **Рівень 1. Контракт і Unary-методи.** `proto/media.proto` (proto3) описує `enum MediaFormat`, повідомлення `ProcessMediaRequest`, `JobResponse`, `GetJobStatusRequest`, `JobStatusResponse` та сервіс `MediaService`. Сервер слухає TCP-порт `:50051` (`net.Listen`), структура `server` вбудовує `pb.UnimplementedMediaServiceServer`, завдання зберігаються в пам'яті під захистом `sync.RWMutex`. `SubmitJob` генерує UUID, зберігає завдання зі статусом `QUEUED` і повертає `JobResponse`. `GetJobStatus` шукає завдання за `job_id`; якщо його немає — повертає `codes.NotFound` через `status.Errorf()`.
- **Рівень 2. Server Streaming і клієнт.** Метод `TrackProgress(GetJobStatusRequest) returns (stream ProgressUpdate)` перевіряє існування завдання й за таймером (`time.NewTicker`) імітує обробку: 25% — «Demuxing input stream», 50% — «Encoding video frames», 75% — «Remuxing audio and headers», 100% — «Process completed successfully». На кожному кроці оновлення надсилається через `stream.Send()`, а при 100% статус завдання в пам'яті змінюється на `COMPLETED`. Сервер відстежує `stream.Context().Done()`, тому при розриві з'єднання клієнтом обробка негайно зупиняється, а горутина не витікає. Клієнт (`cmd/client/main.go`) створює з'єднання через `grpc.NewClient()` з `insecure.NewCredentials()`, викликає `SubmitJob`, читає потік у циклі `stream.Recv()` до `io.EOF`, після чого викликає `GetJobStatus` для виведення фінального стану.
- **Рівень 3. Interceptors і Metadata.**
  - Unary Interceptor `serverInterceptor` через `metadata.FromIncomingContext` перевіряє заголовок `x-api-key`. Якщо його немає або ключ хибний — виклик переривається зі статусом `status.Error(codes.Unauthenticated, "Invalid or missing API key")`. Крім того, фіксуються час початку, адреса клієнта (`peer.FromContext`), метод (`info.FullMethod`) та тривалість (`time.Since`), після чого виводиться структурований лог. Підключення: `grpc.NewServer(grpc.UnaryInterceptor(serverInterceptor), ...)`.
  - Клієнт формує контекст через `metadata.NewOutgoingContext(ctx, metadata.Pairs("x-api-key", ...))`, обробляє помилки сервера через `status.FromError` та `status.Code` і демонструє негативний сценарій: виклик без заголовка та з хибним ключем завершується `codes.Unauthenticated`.
- **Додатково.** Stream Interceptor із такою самою автентифікацією (інакше `TrackProgress` залишався б доступним без токена), порівняння ключа у сталий час (`subtle.ConstantTimeCompare`), валідація запиту (`InvalidArgument` для порожнього `filename`, невказаного формату та `quality_level` поза діапазоном 1–100), коректна зупинка сервера по `Ctrl+C` (`GracefulStop`), ключ і адреса задаються змінними оточення.

## RPC-методи

| Метод | Тип | Дія |
|---|---|---|
| `SubmitJob` | Unary | реєструє завдання, повертає `job_id` зі статусом `QUEUED` |
| `GetJobStatus` | Unary | повертає статус, прогрес і час завершення; `NotFound`, якщо завдання немає |
| `TrackProgress` | Server Streaming | потік оновлень прогресу 25 → 50 → 75 → 100% |

Усі методи вимагають заголовок `x-api-key`.

## Вимоги

- Go 1.22 або новіший
- Visual Studio Code з розширенням Go
- `protoc` (Protocol Buffer Compiler) та плагіни `protoc-gen-go`, `protoc-gen-go-grpc` (потрібні лише для перегенерації коду; згенеровані файли вже є в репозиторії)
- `grpcurl` або Postman (розділ gRPC) для ручної перевірки (необов'язково)

## Запуск

```
go mod tidy
go run ./cmd/server
```

У другому терміналі:

```
go run ./cmd/client
```

Сервер слухає порт `:50051`. Змінні оточення: `MEDIA_API_KEY` (за замовчуванням `secret-media-token`) та `MEDIA_ADDR` (адреса сервера для клієнта, за замовчуванням `localhost:50051`).

Перегенерація коду з контракту:

```
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest

protoc --go_out=. --go_opt=paths=source_relative --go-grpc_out=. --go-grpc_opt=paths=source_relative proto/media.proto
```

Для завершення роботи сервера натисніть `Ctrl+C`.

## Перевірка

Основний сценарій — консольний клієнт (`go run ./cmd/client`): послідовно перевіряє відмову без токена, відмову з хибним ключем, успішний `SubmitJob`, потік `TrackProgress`, фінальний `GetJobStatus` та `NotFound` для неіснуючого завдання.

Ручна перевірка через `grpcurl` (потрібно вказати `.proto`, бо reflection не ввімкнено):

```
grpcurl -plaintext -import-path . -proto proto/media.proto -H "x-api-key: secret-media-token" -d "{\"client_id\":\"c1\",\"filename\":\"a.mov\",\"target_format\":\"MEDIA_FORMAT_MP4\",\"quality_level\":80}" localhost:50051 media.MediaService/SubmitJob
```

```
grpcurl -plaintext -import-path . -proto proto/media.proto -H "x-api-key: secret-media-token" -d "{\"job_id\":\"<ID>\"}" localhost:50051 media.MediaService/TrackProgress
```

Виклик без `-H "x-api-key: ..."` повертає `Code: Unauthenticated`.

## Приклад виводу

Консоль сервера (`go run ./cmd/server`, потім `go run ./cmd/client`):

```
2026/12/05 15:14:16 [SERVER] Starting Media Processing gRPC service on :50051...
2026/12/05 15:15:24 [INTERCEPTOR] Unary call Method=/media.MediaService/SubmitJob Client=[::1]:54636 Auth=REJECTED Status=Unauthenticated Duration=0s
2026/12/05 15:15:24 [INTERCEPTOR] Unary call Method=/media.MediaService/SubmitJob Client=[::1]:54636 Auth=REJECTED Status=Unauthenticated Duration=0s
2026/12/05 15:15:24 [STORAGE] Job registered: ID=1df9655d-e687-48cd-917f-3f0d2355ae71 Filename=input_video.mov TargetFormat=MEDIA_FORMAT_MP4 Status=QUEUED
2026/12/05 15:15:24 [INTERCEPTOR] Unary call Method=/media.MediaService/SubmitJob Client=[::1]:54636 Auth=SUCCESS Status=OK Duration=549.6µs
2026/12/05 15:15:24 [STREAM] Client connected to track progress for JobID=1df9655d-e687-48cd-917f-3f0d2355ae71
2026/12/05 15:15:24 [STREAM] JobID=1df9655d-e687-48cd-917f-3f0d2355ae71 -> Sent stage "Demuxing input stream" (25%)
2026/12/05 15:15:25 [STREAM] JobID=1df9655d-e687-48cd-917f-3f0d2355ae71 -> Sent stage "Encoding video frames" (50%)
2026/12/05 15:15:26 [STREAM] JobID=1df9655d-e687-48cd-917f-3f0d2355ae71 -> Sent stage "Remuxing audio and headers" (75%)
2026/12/05 15:15:26 [STREAM] JobID=1df9655d-e687-48cd-917f-3f0d2355ae71 -> Sent stage "Process completed successfully" (100%)
2026/12/05 15:15:26 [STREAM] Progress tracking finished for JobID=1df9655d-e687-48cd-917f-3f0d2355ae71
2026/12/05 15:15:26 [INTERCEPTOR] Stream call Method=/media.MediaService/TrackProgress Client=[::1]:54636 Auth=SUCCESS Status=OK Duration=2.8007726s
2026/12/05 15:15:26 [INTERCEPTOR] Unary call Method=/media.MediaService/GetJobStatus Client=[::1]:54636 Auth=SUCCESS Status=OK Duration=0s
2026/12/05 15:15:26 [INTERCEPTOR] Unary call Method=/media.MediaService/GetJobStatus Client=[::1]:54636 Auth=SUCCESS Status=NotFound Duration=0s
```

Консольний клієнт (`go run ./cmd/client`):

```
=== Media Processing Service CLI Client ===

[Step 1] Attempting RPC call WITHOUT authentication metadata...
[ERROR] Server responded with gRPC error: rpc error: code = Unauthenticated desc = Invalid or missing API key
[INFO] Authentication enforcement verified successfully.

[INFO] Call with an INCORRECT key was rejected as well (Unauthenticated).

[Step 2] Sending SubmitJob request with valid metadata (x-api-key: secret-media-token)...
[SUCCESS] Job created successfully:
  - Job ID:       1df9655d-e687-48cd-917f-3f0d2355ae71
  - Initial State: QUEUED
  - Submitted At:  2026-12-05 15:15:24

[Step 3] Subscribing to Server Streaming: TrackProgress...
  [25%] Demuxing input stream...
  [50%] Encoding video frames...
  [75%] Remuxing audio and headers...
  [100%] Process completed successfully!

[Step 4] Checking final job status via GetJobStatus RPC...
  - Current Status: COMPLETED
  - Progress:       100%
  - Completed At:   2026-12-05 15:15:26

[INFO] Unknown job_id correctly returns codes.NotFound.

=== Processing pipeline finished successfully ===
```

> Адреси клієнтів мають вигляд `[::1]:порт`, бо `localhost` у Windows розв'язується в IPv6-адресу. Статус `NotFound` у рядку про `GetJobStatus` — це навмисна перевірка неіснуючого `job_id`, а не збій; `Auth=SUCCESS` означає, що автентифікацію пройдено.

## Результат

### Консольний клієнт: відмова без токена, створення завдання, потік прогресу

Виклик без заголовка автентифікації та з хибним ключем відхилено зі статусом `Unauthenticated`; з валідним `x-api-key` створено завдання (`QUEUED`), отримано потік оновлень 25 → 100%, а фінальний `GetJobStatus` повертає `COMPLETED`. Запит із неіснуючим `job_id` коректно завершується `NotFound`. Помилок компіляції немає.

![client](screenshots/01-client.png)

### Консоль сервера: Interceptor, сховище та потік

Видно відхилені виклики (`Auth=REJECTED`, `Unauthenticated`), реєстрацію завдання, надсилання кожної стадії потоку, тривалість Stream-виклику та результат `GetJobStatus` для існуючого й неіснуючого завдання.

![server](screenshots/02-server.png)
