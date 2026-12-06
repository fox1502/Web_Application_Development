# go-pr3-secure-alert-gateway

Практична робота №3 — «Налаштування захищеного каналу mTLS та протокол SMTP».



## Мета роботи

Опанувати принципи PKI та генерації сертифікатів X.509 (Root CA, серверні й клієнтські сертифікати), налаштувати двосторонню автентифікацію (mTLS) за допомогою пакета `crypto/tls`, відправляти електронні листи через SMTP за допомогою `net/smtp`, формувати багатокомпонентні MIME-повідомлення (HTML + вкладення в Base64) і тестувати доставку через локальний емулятор Mailpit.

## Структура проєкту

```
go-pr3-secure-alert-gateway/
├── go.mod
├── certs/
│   ├── generate_certs.sh      # генерація PKI (Linux/macOS)
│   ├── generate_certs.ps1     # генерація PKI (Windows)
│   └── generate_certs.bat     # обгортка для .ps1
├── server/main.go             # mTLS-сервер (шлюз сповіщень)
├── client/main.go             # mTLS-клієнт (агент диспетчеризації)
├── internal/emailservice/
│   └── email.go               # SMTP-сервіс: Send, SendMIME, BuildMIME
├── README.md
└── screenshots/
```

## Що реалізовано

- **Рівень 1. PKI та mTLS-шлюз.** Скрипти `generate_certs.*` створюють Root CA (`ca.crt`, `ca.key`), сертифікат сервера з SAN `DNS:localhost, IP:127.0.0.1` та сертифікат клієнта з `CN=dispatcher-agent-01`, підписані одним CA. Сервер (`server/main.go`) слухає `:8443` через `tls.Listen`, завантажує `ca.crt` у `ClientCAs`, використовує `ClientAuth: tls.RequireAndVerifyClientCert` та `MinVersion: tls.VersionTLS13`. Клієнт (`client/main.go`) підключається через `tls.Dial` зі своїм сертифікатом і довіреним `ca.crt`, надсилає `CRITICAL_ERROR: Database connection timeout on node-04` і отримує підтвердження від сервера. Клієнт без сертифіката відхиляється під час рукостискання.
- **Рівень 2. SMTP-сповіщення.** Пакет `internal/emailservice` на базі `net/smtp` містить параметризовану функцію `Send(to, subject, body)` з коректними заголовками `From`, `To`, `Subject`, `Date`, `MIME-Version` (тема кодується через `mime.QEncoding` для кирилиці, переноси рядків у заголовках вилучаються, щоб унеможливити ін'єкцію заголовків). Після успішного прийому повідомлення сервер автоматично надсилає лист на `duty-engineer@internal.net` із текстом інциденту та часом реєстрації. Автентифікація `smtp.PlainAuth` вмикається, лише якщо задано `SMTP_USER`.
- **Рівень 3. Zero Trust-аудит та MIME.** Сервер після рукостискання викликає `ConnectionState()`, бере сертифікат клієнта з `PeerCertificates[0]` і читає `Subject.CommonName`, серійний номер та термін дії; ці дані пишуться в системний лог і в лист («Запит надійшов від верифікованого пристрою [CN=dispatcher-agent-01]»). Лист — `multipart/mixed` з унікальним `boundary`: секція 1 — HTML із таблицею та червоним індикатором тривоги (усі значення екрануються через `html.EscapeString`), секція 2 — вкладення `incident_report.log` у Base64 (`encoding/base64`, рядки по 76 символів за RFC 2045).

Додатково: ліміт розміру повідомлення (4 КБ), таймаути читання/запису, Graceful Shutdown по `Ctrl+C` (закриття слухача та очікування активних з'єднань через `sync.WaitGroup`). Якщо SMTP недоступний, сервер відповідає `[SERVER]: ALERT RECEIVED AND VERIFIED` (інцидент прийнято, але лист не відправлено), а при успіху — `[SERVER]: ALERT PROCESSED AND DISPATCHED`.

## Налаштування через змінні середовища (сервер)

| Змінна | Значення за замовчуванням | Призначення |
|---|---|---|
| `SMTP_ADDR` | `127.0.0.1:1025` | адреса SMTP-сервера |
| `SMTP_FROM` | `gateway@internal.net` | відправник |
| `ALERT_TO` | `duty-engineer@internal.net` | отримувач |
| `SMTP_USER` / `SMTP_PASS` | порожні | логін/пароль (для зовнішнього SMTP) |

## Вимоги

- Go 1.22 або новіший
- `openssl`
- Mailpit (або MailHog)

## Запуск

1. Згенерувати сертифікати (один раз):

   ```
   # Linux/macOS
   ./certs/generate_certs.sh
   # Windows
   .\certs\generate_certs.ps1
   ```

2. Запустити Mailpit (SMTP `:1025`, веб-інтерфейс `http://localhost:8025`):

   ```
   docker run -d -p 1025:1025 -p 8025:8025 axllent/mailpit
   ```

3. Запустити сервер (термінал 1):

   ```
   go run ./server
   ```

4. Запустити клієнт (термінал 2):

   ```
   go run ./client
   # або зі своїм текстом тривоги:
   go run ./client "CRITICAL_ERROR: Power loss on substation-12"
   ```

5. Перевірити відхилення неавторизованого доступу (термінал 3):

   ```
   curl -k https://localhost:8443
   openssl s_client -connect localhost:8443 -CAfile certs/ca.crt
   ```

Для завершення сервера натисніть `Ctrl+C`.

## Результат

### Генерація сертифікатів

![certs](screenshots/01-generate-certs.png)

### Сервер і клієнт: успішне mTLS-з'єднання, аудит Zero Trust, відправка листа

![server-client](screenshots/02-server-client.png)

### Відхилення клієнта без сертифіката

![reject](screenshots/03-reject-no-cert.png)

### Mailpit: HTML-лист із таблицею тривоги

![mailpit-html](screenshots/04-mailpit-html.png)

### Mailpit: вкладення `incident_report.log`

![mailpit-attachment](screenshots/05-mailpit-attachment.png)

Під час запуску не виникає помилок компіляції та `go vet`; неавторизоване підключення завершується помилкою рукостискання (`tls: client didn't provide a certificate`), а сервер продовжує працювати.
