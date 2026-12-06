package main

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"log"
	"os"
	"strings"
	"time"
)

func main() {
	fmt.Println("=== Агент диспетчеризації (mTLS Client) ===")

	addr := "127.0.0.1:8443"
	alert := "CRITICAL_ERROR: Database connection timeout on node-04"
	if len(os.Args) > 1 {
		alert = strings.Join(os.Args[1:], " ")
	}

	clientCert, err := tls.LoadX509KeyPair("certs/client.crt", "certs/client.key")
	if err != nil {
		log.Fatalf("[КЛІЄНТ] Не вдалося завантажити сертифікат клієнта: %v", err)
	}
	fmt.Printf("[КЛІЄНТ] Завантажено сертифікат клієнта: client.crt (CN=%s)\n", certCN(clientCert))

	caPEM, err := os.ReadFile("certs/ca.crt")
	if err != nil {
		log.Fatalf("[КЛІЄНТ] Не вдалося прочитати ca.crt: %v", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		log.Fatal("[КЛІЄНТ] ca.crt не містить валідних сертифікатів")
	}

	cfg := &tls.Config{
		Certificates: []tls.Certificate{clientCert},
		RootCAs:      pool,
		MinVersion:   tls.VersionTLS13,
		ServerName:   "localhost",
	}

	fmt.Printf("[КЛІЄНТ] Підключення до шлюзу %s...\n", addr)
	conn, err := tls.Dial("tcp", addr, cfg)
	if err != nil {
		log.Fatalf("[КЛІЄНТ] Помилка підключення: %v", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))

	fmt.Printf("[КЛІЄНТ] mTLS-рукостискання успішне. Використано протокол %s\n",
		tls.VersionName(conn.ConnectionState().Version))

	fmt.Printf("[КЛІЄНТ] Відправка алерту: %s\n", alert)
	if _, err := fmt.Fprintf(conn, "%s\n", alert); err != nil {
		log.Fatalf("[КЛІЄНТ] Помилка відправки: %v", err)
	}

	resp, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		log.Fatalf("[КЛІЄНТ] Помилка читання відповіді (можливо, сертифікат відхилено): %v", err)
	}
	fmt.Printf("[КЛІЄНТ] Відповідь від сервера: %s\n", strings.TrimSpace(resp))
	fmt.Println("[КЛІЄНТ] Сесію успішно завершено.")
}

func certCN(c tls.Certificate) string {
	if len(c.Certificate) == 0 {
		return "?"
	}
	x, err := x509.ParseCertificate(c.Certificate[0])
	if err != nil {
		return "?"
	}
	return x.Subject.CommonName
}
