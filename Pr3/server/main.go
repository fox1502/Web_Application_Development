package main

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"html"
	"log"
	"net"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"secure-alert-gateway/internal/emailservice"
)

const (
	listenAddr  = ":8443"
	maxMsgBytes = 4096
	readTimeout = 15 * time.Second
	dutyEmail   = "duty-engineer@internal.net"
)

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

type gateway struct {
	mail     *emailservice.Service
	smtpAddr string
	to       string
	wg       sync.WaitGroup
}

func main() {
	smtpAddr := getenv("SMTP_ADDR", "127.0.0.1:1025")
	_, smtpPort, _ := net.SplitHostPort(smtpAddr)
	fmt.Printf("=== Захищений шлюз критичних сповіщень (mTLS: 8443, SMTP Target: %s) ===\n", smtpPort)

	cert, err := tls.LoadX509KeyPair("certs/server.crt", "certs/server.key")
	if err != nil {
		log.Fatalf("[СЕРВЕР] Не вдалося завантажити сертифікат сервера: %v", err)
	}
	caPEM, err := os.ReadFile("certs/ca.crt")
	if err != nil {
		log.Fatalf("[СЕРВЕР] Не вдалося прочитати ca.crt: %v", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		log.Fatal("[СЕРВЕР] ca.crt не містить валідних PEM-сертифікатів")
	}
	fmt.Printf("[СЕРВЕР] Пул CA завантажено: ca.crt (%d сертифікат)\n", len(pool.Subjects()))

	tlsCfg := &tls.Config{
		Certificates: []tls.Certificate{cert},
		ClientAuth:   tls.RequireAndVerifyClientCert,
		ClientCAs:    pool,
		MinVersion:   tls.VersionTLS13,
	}

	g := &gateway{
		smtpAddr: smtpAddr,
		to:       getenv("ALERT_TO", dutyEmail),
		mail: emailservice.New(emailservice.Config{
			Addr:     smtpAddr,
			From:     getenv("SMTP_FROM", "gateway@internal.net"),
			Username: os.Getenv("SMTP_USER"),
			Password: os.Getenv("SMTP_PASS"),
		}),
	}

	ln, err := tls.Listen("tcp", listenAddr, tlsCfg)
	if err != nil {
		log.Fatalf("[СЕРВЕР] Не вдалося відкрити порт: %v", err)
	}
	fmt.Println("[СЕРВЕР] Слухач mTLS відкрито на порту :8443")

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sig
		fmt.Println("\n[СЕРВЕР] Отримано сигнал завершення, зупиняю прийом з'єднань...")
		ln.Close()
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				break
			}
			log.Printf("[ПОМИЛКА] Accept: %v", err)
			continue
		}
		g.wg.Add(1)
		go g.handle(conn)
	}

	g.wg.Wait()
	fmt.Println("[СЕРВЕР] Усі з'єднання завершено. Роботу закінчено.")
}

func (g *gateway) handle(conn net.Conn) {
	defer g.wg.Done()
	defer conn.Close()

	remote := conn.RemoteAddr().String()
	tlsConn, ok := conn.(*tls.Conn)
	if !ok {
		return
	}

	_ = tlsConn.SetDeadline(time.Now().Add(readTimeout))
	if err := tlsConn.Handshake(); err != nil {
		log.Printf("[ВІДХИЛЕНО] %s: рукостискання не пройдено: %v", remote, err)
		return
	}
	fmt.Printf("[ПІДКЛЮЧЕННЯ] Встановлено TLS-з'єднання від %s\n", remote)

	state := tlsConn.ConnectionState()
	if len(state.PeerCertificates) == 0 {
		log.Printf("[ВІДХИЛЕНО] %s: клієнт не надав сертифікат", remote)
		return
	}
	peer := state.PeerCertificates[0]
	cn := peer.Subject.CommonName
	serial := peer.SerialNumber.Text(16)
	fmt.Printf("[АУДИТ ZERO TRUST] Клієнт верифікований: CN=%s, Серійний номер=%s, Дійсний до=%s\n",
		cn, serial, peer.NotAfter.Format(time.RFC3339))

	reader := bufio.NewReaderSize(tlsConn, maxMsgBytes)
	line, err := reader.ReadString('\n')
	if err != nil && line == "" {
		log.Printf("[ПОМИЛКА] %s: не вдалося прочитати повідомлення: %v", remote, err)
		return
	}
	incident := strings.TrimSpace(line)
	if incident == "" {
		fmt.Fprint(tlsConn, "[SERVER]: EMPTY ALERT REJECTED\n")
		return
	}
	fmt.Printf("[ПОВІДОМЛЕННЯ] Отримано інцидент: %s\n", incident)

	reply := "[SERVER]: ALERT PROCESSED AND DISPATCHED"
	if err := g.dispatch(incident, remote, cn, serial, peer); err != nil {
		log.Printf("[SMTP] ❌ Помилка відправки: %v", err)
		reply = "[SERVER]: ALERT RECEIVED AND VERIFIED"
	} else {
		fmt.Println("[SMTP] ✅ Лист про аварію успішно доставлено до поштового шлюзу!")
	}

	_ = tlsConn.SetWriteDeadline(time.Now().Add(readTimeout))
	fmt.Fprintf(tlsConn, "%s\n", reply)
	fmt.Printf("[ВІДПОВІДЬ] Клієнту надіслано статус: %s\n", reply)
}

func (g *gateway) dispatch(incident, remote, cn, serial string, peer *x509.Certificate) error {
	now := time.Now()
	fmt.Println("[SMTP] Формування MIME-повідомлення (HTML + вкладення incident_report.log)...")

	identity := fmt.Sprintf("CN=%s", cn)
	report := fmt.Sprintf(`=== INCIDENT AUDIT REPORT ===
Час реєстрації : %s
Джерело (addr) : %s
Клієнт (CN)    : %s
Серійний номер : %s
Сертифікат від : %s
Сертифікат до  : %s
Видавець (CA)  : %s
Повідомлення   : %s
`, now.Format(time.RFC3339), remote, cn, serial,
		peer.NotBefore.Format(time.RFC3339), peer.NotAfter.Format(time.RFC3339),
		peer.Issuer.CommonName, incident)

	htmlBody := fmt.Sprintf(`<!DOCTYPE html>
<html><body style="font-family:Arial,sans-serif;background:#f4f4f4;padding:20px">
<div style="max-width:600px;margin:auto;background:#fff;border:1px solid #ddd">
<div style="background:#c62828;color:#fff;padding:16px;font-size:20px">
<span style="display:inline-block;width:14px;height:14px;border-radius:50%%;background:#ff5252;border:2px solid #fff;margin-right:8px"></span>
КРИТИЧНА ТРИВОГА</div>
<p style="padding:0 16px">Запит надійшов від верифікованого пристрою <b>[%s]</b></p>
<table style="width:100%%;border-collapse:collapse;margin:0 0 16px 0">
<tr><td style="padding:8px 16px;border-top:1px solid #eee;width:35%%"><b>Час події</b></td><td style="border-top:1px solid #eee">%s</td></tr>
<tr><td style="padding:8px 16px;border-top:1px solid #eee"><b>Джерело</b></td><td style="border-top:1px solid #eee">%s</td></tr>
<tr><td style="padding:8px 16px;border-top:1px solid #eee"><b>Ідентифікатор (CN)</b></td><td style="border-top:1px solid #eee">%s</td></tr>
<tr><td style="padding:8px 16px;border-top:1px solid #eee"><b>Серійний номер</b></td><td style="border-top:1px solid #eee">%s</td></tr>
<tr><td style="padding:8px 16px;border-top:1px solid #eee"><b>Сертифікат дійсний до</b></td><td style="border-top:1px solid #eee">%s</td></tr>
<tr><td style="padding:8px 16px;border-top:1px solid #eee"><b>Повідомлення</b></td><td style="border-top:1px solid #eee;color:#c62828"><b>%s</b></td></tr>
</table></div></body></html>`,
		html.EscapeString(identity), now.Format("02.01.2006 15:04:05"), html.EscapeString(remote),
		html.EscapeString(cn), html.EscapeString(serial), peer.NotAfter.Format("02.01.2006"),
		html.EscapeString(incident))

	fmt.Printf("[SMTP] Надсилання email на %s через %s...\n", g.to, g.smtpAddr)
	return g.mail.SendMIME(g.to, "[ТРИВОГА] "+incident, htmlBody, emailservice.Attachment{
		Filename:    "incident_report.log",
		ContentType: "text/plain; charset=UTF-8",
		Data:        []byte(report),
	})
}
