# Практична робота №10. Комунікація у реальному часі та система нотифікацій

**Варіант 1** — Гаджети та електроніка
**Кімната:** `order_<orderId>` | **WebSocket-подія:** `orderStatusChanged`
**Email:** підтвердження покупки гаджета та зміна статусу гарантії

Виконала: Бецанич Тетяна група КН-41

## Опис проєкту

Backend на NestJS для інтернет-магазину гаджетів. У проєкті реалізовано:

- **WebSocket Gateway** (`EventsGateway`, Socket.IO): підключення/відключення, `ping`/`pong`, broadcast (`globalAlert`)
- **Кімнати (Rooms)**: `joinRoom`, `leaveRoom`, метод `emitToRoom()`
- **SSE**: `GET /notifications/events/stream` — кожні 5 секунд надсилає статус сервера, кількість підключень і час
- **Mailpit** (SMTP-пастка) через Docker Compose
- **MailService** (nodemailer) з HTML-шаблоном листа
- **REST**: `PATCH /orders/:id/status` (також `POST`) — одночасно надсилає WebSocket-подію в кімнату `order_<id>` та лист покупцю
- **client.html** — тестовий клієнт

## Структура

```
src/
  main.ts
  app.module.ts
  notifications/   # EventsGateway, NotificationsController (SSE)
  mail/            # MailService (nodemailer)
  orders/          # замовлення + бізнес-сценарій сповіщення
public/client.html
docker-compose.yml
```

## Запуск

```bash
npm install
docker compose up -d      # Mailpit: SMTP 1025, Web UI 8025
npm run start
```

- Клієнт: http://localhost:3000/client.html
- Mailpit: http://localhost:8025

## Перевірка

1. Відкрити `client.html` у двох вкладках, надіслати повідомлення — воно з'явиться в обох (broadcast).
2. У вкладці ввести `order_101`, натиснути «Приєднатись».
3. Натиснути «Підключитись до SSE» — кожні 5 с приходять оновлення.
4. Змінити статус замовлення:

```bash
curl -X PATCH http://localhost:3000/orders/101/status \
  -H "Content-Type: application/json" \
  -d '{"status":"SHIPPED","customerEmail":"client@example.com"}'
```

5. У `client.html` з'явиться подія `orderStatusChanged`, а в Mailpit — лист.

Доступні статуси: `NEW`, `PAID`, `SHIPPED`, `DELIVERED`, `WARRANTY_ACTIVATED`, `CANCELLED`.
Тестові замовлення: `101`, `102`, `103`.

## Скриншоти

**1. Консоль сервера: підключення клієнтів, вхід у кімнату, сповіщення, відправка листа (помилок немає):**

![Консоль сервера](screenshots/1-console.png)

**2. Broadcast: повідомлення від одного клієнта отримали обидві вкладки:**

![Broadcast](screenshots/2-broadcast.png)

**3. Приєднання до кімнати `order_101` та SSE-потік (оновлення кожні 5 секунд):**

![Кімната та SSE](screenshots/3-room-sse.png)

**4. Зміна статусу замовлення (PATCH-запит):**

![PATCH-запит](screenshots/4-patch.png)

**5. Подія `orderStatusChanged` прийшла в кімнату `order_101`:**

![Подія в кімнаті](screenshots/5-room-event.png)

**6. Листи про зміну статусу у вхідних Mailpit:**

![Mailpit](screenshots/6-mailpit-list.png)

**7. Відкритий лист з HTML-шаблоном:**

![Лист](screenshots/7-mail-opened.png)

## Відповіді на контрольні питання (коротко)

1. **HTTP vs WebSocket**: HTTP — запит-відповідь, ініціює клієнт, кожен запит окремий. WebSocket — одне постійне двостороннє з'єднання, сервер може надсилати дані сам.
2. **Socket.IO над чистим WebSocket**: автоматичне перепідключення, кімнати, broadcast, іменовані події, fallback на long-polling, acknowledgements.
3. **Broadcasting**: надсилання події всім підключеним клієнтам (`server.emit`), на відміну від `client.emit`, що адресує одному сокету.
4. **Rooms**: групи сокетів; join виконує сервер, щоб клієнт не міг сам підписатися на чужі кімнати без перевірки.
5. **SSE**: односторонній потік сервер → клієнт поверх HTTP. Доцільний для стрічок, метрик, прогрес-барів, де клієнт нічого не надсилає.
6. **Формат text/event-stream**: поля `data`, `id`, `event`, `retry`; повідомлення розділяються порожнім рядком.
7. **RxJS у NestJS**: `Observable` описує потік подій, `@Sse()` перетворює його на SSE-відповідь.
8. **SMTP-пастка**: локальний сервер, що перехоплює листи і не відправляє їх реальним адресатам — безпечне тестування.
9. **WebSocket + Email**: WebSocket — миттєво в активній вкладці, email — для користувачів офлайн і як довготривале підтвердження.
