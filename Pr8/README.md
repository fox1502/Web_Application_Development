# media-pipeline

Практична робота №8 — «Асинхронна обробка черг та роздача потокового медіа HLS».


## Мета роботи

Опанувати асинхронну архітектуру на основі брокера повідомлень RabbitMQ (AMQP 0-9-1), розгортання брокера через Docker Compose, розробку Producer та Worker на Go з ручним підтвердженням доставки (`Ack`/`Nack`), горизонтальне масштабування обробки через пул горутин і QoS Prefetch, надійність черг через Dead Letter Exchange, а також специфікацію HTTP Live Streaming (HLS) і роздачу маніфестів та сегментів через HTTP-сервер на Go. Предметна область — конвеєр відеообробки: завдання на підготовку медіапотоку ставиться в чергу, обробляється воркерами, готовий потік роздається клієнтам.

## Структура проєкту

```
media-pipeline/
├── cmd/
│   ├── producer/
│   │   └── main.go        # публікація завдань у чергу
│   ├── worker/
│   │   └── main.go        # пул воркерів, ACK/NACK, graceful shutdown
│   └── server/
│       └── main.go        # HTTP-сервер: HLS (/hls/) + вебсторінка (/)
├── internal/
│   └── mq/
│       └── mq.go          # спільна топологія RabbitMQ (черги, DLX)
├── model/
│   └── task.go            # VideoTask, валідація, декодування JSON
├── hls/                   # playlist.m3u8 та сегменти segment_000.ts ...
├── static/
│   └── index.html         # вебплеєр на hls.js
├── docs/                  # відповіді на контрольні питання
├── screenshots/
├── docker-compose.yml
├── go.mod
├── go.sum
└── README.md
```

## Що реалізовано

- **Рівень 1. RabbitMQ, Producer, базовий Worker.** `docker-compose.yml` піднімає `rabbitmq:3-management` (порти `5672` і `15672`). Модель `model.VideoTask` містить `ID` (UUID), `Filename`, `Resolution`, `CreatedAt`. Producer підключається через `amqp.Dial()`, оголошує стійку чергу `video_tasks`, серіалізує завдання в JSON і публікує його з `amqp.Persistent`; додатково використовуються publisher confirms — Producer чекає підтвердження від брокера. Worker читає чергу через `ch.Consume()` з `autoAck = false`, десеріалізує JSON, логує початок і завершення обробки та надсилає `msg.Ack(false)`.
- **Рівень 2. Пул воркерів і роздача HLS.**
  - Worker виставляє `ch.Qos(3, 0, false)` і запускає пул із 3 горутин, що конкурентно читають один канал `msgs`; обробка імітується `time.Sleep(1 * time.Second)`. Кількість горутин і prefetch змінюються прапорцями `-workers` та `-prefetch`.
  - Graceful Shutdown: при `os.Interrupt` / `SIGTERM` споживача скасовано через `ch.Cancel()` — нові повідомлення не надходять, активні завдання допрацьовуються, канал `msgs` закривається, горутини завершуються, а `sync.WaitGroup` дочікується їх виходу. Жодне завдання не втрачається.
  - Каталог `hls/` містить `playlist.m3u8` і сегменти по 3 секунди (створено через FFmpeg). `cmd/server` роздає їх на `:8080`; мідлварка `hlsHeaders` за розширенням виставляє `.m3u8` → `application/vnd.apple.mpegurl` + `Cache-Control: no-cache`, `.ts` → `video/MP2T` + `Cache-Control: max-age=3600`, а також `Access-Control-Allow-Origin: *` для всіх медіафайлів. Підтримуються `Range`-запити (потрібні VLC) та CORS preflight (`OPTIONS`).
- **Рівень 3. DLX і вебплеєр.**
  - Оголошено обмінник `tasks_dlx` (direct), чергу `video_tasks_dlq`, зв'язану з ним ключем `dead_letter`, а основну чергу `video_tasks` створено з аргументами `x-dead-letter-exchange` і `x-dead-letter-routing-key`. Якщо JSON пошкоджений або роздільна здатність не підтримується (`360p`, `480p`, `720p`, `1080p`), Worker виконує `msg.Nack(false, false)`, і брокер перенаправляє повідомлення до `video_tasks_dlq` без втрати. Топологію оголошує спільний пакет `internal/mq`, тому параметри черги в Producer і Worker завжди збігаються.
  - `static/index.html` — вебплеєр на `hls.js` (для Safari — нативний HLS): показує відео, кількість завантажених сегментів та журнал їх довантаження. Сервер віддає його за адресою http://localhost:8080/.
- **Додатково.** Повтори підключення до брокера при старті (контейнер може ще завантажуватися), логування HTTP-запитів (метод, шлях, код, `Content-Type`, байти), відмова віддавати файли з іншими розширеннями та лістинг каталогу (`404`), коректна зупинка HTTP-сервера, адреса брокера через `AMQP_URL`.

## Компоненти

| Компонент | Команда | Призначення |
|---|---|---|
| RabbitMQ | `docker compose up -d` | брокер повідомлень, панель http://localhost:15672 (guest / guest) |
| Producer | `go run ./cmd/producer` | публікує завдання в `video_tasks` |
| Worker | `go run ./cmd/worker` | пул воркерів, ACK / NACK → DLQ |
| Server | `go run ./cmd/server` | HLS-потік та вебплеєр на `:8080` |

Прапорці Producer: `-n` (кількість завдань), `-file`, `-res`, `-bad` (пошкоджений JSON), `-bad-res` (непідтримувана роздільна здатність), `-demo` (2 валідні + 2 некоректні завдання).

## Вимоги

- Go 1.22 або новіший
- Docker Desktop (Docker Compose)
- Visual Studio Code з розширенням Go
- FFmpeg — лише для самостійної генерації HLS (готовий потік уже є в `hls/`)
- VLC (необов'язково, для перевірки потоку)
- `curl` (у PowerShell потрібно викликати `curl.exe`)

## Запуск

```
docker compose up -d
go mod tidy
```

Перевірити панель керування: http://localhost:15672 (логін і пароль `guest`).

Далі — у окремих терміналах:

```
go run ./cmd/worker
go run ./cmd/producer -demo
go run ./cmd/server
```

Вебплеєр: http://localhost:8080/. Зупинка Worker і Server — `Ctrl+C`; зупинка брокера — `docker compose down`.

> Якщо під час перших спроб черга `video_tasks` уже була створена без DLX-аргументів, RabbitMQ поверне `PRECONDITION_FAILED`. Видаліть чергу у вебпанелі (Queues → `video_tasks` → Delete) або виконайте `docker compose down -v`.

### Генерація власного HLS

```
ffmpeg -i test.mp4 -c:v copy -c:a copy -hls_time 3 -hls_list_size 0 -hls_segment_filename "hls/segment_%03d.ts" hls/playlist.m3u8
```

## Перевірка

Базове проходження: `go run ./cmd/producer -n 5`, у вебпанелі RabbitMQ (вкладка Queues) відстежити лічильники `Ready` / `Unacked` / `Total` черги `video_tasks`.

DLX: `go run ./cmd/producer -demo` — два завдання обробляються, а пошкоджений JSON і непідтримувана роздільна здатність потрапляють у `video_tasks_dlq` (видно у вебпанелі: Queues → `video_tasks_dlq`, Get messages).

HLS-заголовки:

```
curl.exe -I http://localhost:8080/hls/playlist.m3u8
curl.exe -I http://localhost:8080/hls/segment_000.ts
```

Вебплеєр: відкрити http://localhost:8080/, у DevTools → Network побачити послідовне довантаження `.ts`-сегментів. VLC: Media → Open Network Stream → `http://localhost:8080/hls/playlist.m3u8`.

## Приклад виводу

Worker (`go run ./cmd/worker`; після нього `go run ./cmd/producer -demo`; зупинка по `Ctrl+C`):

```
2026/12/05 17:01:47 [WORKER] Connecting to RabbitMQ at amqp://guest:guest@localhost:5672/...
2026/12/05 17:01:47 [WORKER] Successfully connected. Declaring queues and DLX binding...
2026/12/05 17:01:47 [WORKER] Starting Worker Pool with 3 concurrent goroutines (QoS Prefetch=3)...
2026/12/05 17:01:49 [WORKER-1] Received task ID=40da7d77-c6d0-4595-8a6e-5b31e08aeeca Filename="keynote.mp4" Res="1080p"
2026/12/05 17:01:49 [WORKER-2] Received task ID=a621cd4b-8b21-4dcd-afdf-9d8a472ba031 Filename="intro.mov" Res="720p"
2026/12/05 17:01:49 [WORKER-3] Received task ID=bad-task-payload (invalid payload)
2026/12/05 17:01:49 [WORKER-3] [ERROR] unmarshaling failed: unexpected end of JSON input -> Sending NACK (requeue=false) to DLX
2026/12/05 17:01:49 [WORKER-3] Received task ID=eb05ccb3-b68d-4e8b-a5b8-f793768e0a8b (invalid payload)
2026/12/05 17:01:49 [WORKER-3] [ERROR] unsupported resolution "8k" -> Sending NACK (requeue=false) to DLX
2026/12/05 17:01:50 [WORKER-1] [DONE] Task ID=40da7d77-c6d0-4595-8a6e-5b31e08aeeca processed successfully -> Sending ACK
2026/12/05 17:01:50 [WORKER-2] [DONE] Task ID=a621cd4b-8b21-4dcd-afdf-9d8a472ba031 processed successfully -> Sending ACK
2026/12/05 17:01:54 [WORKER] Shutdown signal received: stop consuming, waiting for active tasks...
2026/12/05 17:01:54 [WORKER-3] Stopped
2026/12/05 17:01:54 [WORKER-2] Stopped
2026/12/05 17:01:54 [WORKER-1] Stopped
2026/12/05 17:01:54 [WORKER] All workers finished. Bye!
```

Producer (`go run ./cmd/producer -demo`):

```
2026/12/05 17:01:49 [PRODUCER] Connecting to RabbitMQ at amqp://guest:guest@localhost:5672/...
2026/12/05 17:01:49 [PRODUCER] Published task ID=40da7d77-c6d0-4595-8a6e-5b31e08aeeca Filename="keynote.mp4" Res="1080p"
2026/12/05 17:01:49 [PRODUCER] Published task ID=a621cd4b-8b21-4dcd-afdf-9d8a472ba031 Filename="intro.mov" Res="720p"
2026/12/05 17:01:49 [PRODUCER] Published MALFORMED payload (ID=bad-task-payload)
2026/12/05 17:01:49 [PRODUCER] Published task ID=eb05ccb3-b68d-4e8b-a5b8-f793768e0a8b Filename="legacy.avi" Res="8k"
```

Заголовки HLS (`curl -I`):

```
HTTP/1.1 200 OK
Access-Control-Allow-Origin: *
Cache-Control: no-cache
Content-Type: application/vnd.apple.mpegurl

HTTP/1.1 200 OK
Accept-Ranges: bytes
Cache-Control: max-age=3600
Content-Type: video/MP2T
```

Сервер (`go run ./cmd/server`):

```
[SERVER] Media streaming server started on http://localhost:8080
[HTTP] GET /hls/playlist.m3u8 200 OK Content-Type: application/vnd.apple.mpegurl [Bytes: 253]
[HTTP] GET /hls/segment_000.ts 200 OK Content-Type: video/MP2T [Bytes: 90428]
[HTTP] GET /hls/segment_001.ts 200 OK Content-Type: video/MP2T [Bytes: 90992]
```

## Результат

### RabbitMQ: черга `video_tasks` та лічильники

Вебпанель керування RabbitMQ у Docker. Черга `video_tasks` створена з аргументами `x-dead-letter-exchange: tasks_dlx` і `x-dead-letter-routing-key: dead_letter`; п'ять повідомлень очікують обробки (`Ready = 5`, `Unacked = 0`).

![rabbitmq](screenshots/01-rabbitmq.png)

### Producer

Публікація чотирьох завдань: два валідних, пошкоджений JSON та завдання з непідтримуваною роздільною здатністю `8k`.

![producer](screenshots/03-producer.png)

### Worker: пул горутин, ACK і NACK у DLX

Три воркери отримують завдання паралельно (`QoS Prefetch=3`). Валідні завдання підтверджуються (`Sending ACK`), а пошкоджений JSON і непідтримувана роздільна здатність відхиляються з `requeue=false` (`Sending NACK ... to DLX`). Після `Ctrl+C` споживач зупиняється, активні завдання допрацьовуються, усі воркери завершуються коректно.

![worker](screenshots/02-worker.png)

### Dead Letter Queue у вебпанелі

Відхилені повідомлення не втрачені: у черзі `video_tasks_dlq` знаходяться 2 повідомлення (`Ready = 2`).

![dlq](screenshots/04-dlq.png)

Вміст повідомлення в DLQ: обмінник `tasks_dlx`, ключ `dead_letter`, заголовок `x-death` із причиною `rejected` та вихідною чергою `video_tasks`, оригінальний (обірваний) JSON у `Payload`.

![dlq-message](screenshots/04b-dlq-message.png)

### HLS-сервер: заголовки та логи

`curl.exe -I` для маніфесту й сегмента: `.m3u8` — `application/vnd.apple.mpegurl` та `Cache-Control: no-cache`; `.ts` — `video/MP2T` та `Cache-Control: max-age=3600`; для обох виставлено `Access-Control-Allow-Origin: *`. Ліворуч — логи HTTP-сервера.

![server](screenshots/05-server.png)

### Вебплеєр і вкладка Network

Сторінка http://localhost:8080/ відтворює потік через hls.js: маніфест розібрано, п'ять сегментів `segment_000.ts` – `segment_004.ts` завантажено послідовно (у DevTools усі зі статусом `200`).

![player](screenshots/06-player.png)

### VLC

Відкриття потоку `http://localhost:8080/hls/playlist.m3u8` в автономному медіаплеєрі VLC (Media → Open Network Stream): відео відтворюється, тривалість — 15 секунд.

![vlc](screenshots/07-vlc.png)
