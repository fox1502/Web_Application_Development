package emailservice

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"mime"
	"net/smtp"
	"strings"
	"time"
)

type Config struct {
	Addr     string
	From     string
	Username string
	Password string
}

type Service struct {
	cfg Config
}

func New(cfg Config) *Service {
	return &Service{cfg: cfg}
}

type Attachment struct {
	Filename    string
	ContentType string
	Data        []byte
}

func (s *Service) auth() smtp.Auth {
	if s.cfg.Username == "" {
		return nil
	}
	host := s.cfg.Addr
	if i := strings.LastIndex(host, ":"); i >= 0 {
		host = host[:i]
	}
	return smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, host)
}

func sanitizeHeader(v string) string {
	v = strings.ReplaceAll(v, "\r", " ")
	return strings.ReplaceAll(v, "\n", " ")
}

func baseHeaders(from, to, subject string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\n", sanitizeHeader(from))
	fmt.Fprintf(&b, "To: %s\r\n", sanitizeHeader(to))
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("UTF-8", sanitizeHeader(subject)))
	fmt.Fprintf(&b, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	b.WriteString("MIME-Version: 1.0\r\n")
	return b.String()
}

func (s *Service) Send(to, subject, body string) error {
	var b strings.Builder
	b.WriteString(baseHeaders(s.cfg.From, to, subject))
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
	b.WriteString(wrap76(base64.StdEncoding.EncodeToString([]byte(body))))
	return smtp.SendMail(s.cfg.Addr, s.auth(), s.cfg.From, []string{to}, []byte(b.String()))
}

func (s *Service) SendMIME(to, subject, htmlBody string, att Attachment) error {
	msg, err := BuildMIME(s.cfg.From, to, subject, htmlBody, att)
	if err != nil {
		return err
	}
	return smtp.SendMail(s.cfg.Addr, s.auth(), s.cfg.From, []string{to}, msg)
}

func BuildMIME(from, to, subject, htmlBody string, att Attachment) ([]byte, error) {
	raw := make([]byte, 12)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	boundary := "ALERT-" + hex.EncodeToString(raw)

	var b strings.Builder
	b.WriteString(baseHeaders(from, to, subject))
	fmt.Fprintf(&b, "Content-Type: multipart/mixed; boundary=\"%s\"\r\n\r\n", boundary)

	fmt.Fprintf(&b, "--%s\r\n", boundary)
	b.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
	b.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
	b.WriteString(wrap76(base64.StdEncoding.EncodeToString([]byte(htmlBody))))
	b.WriteString("\r\n")

	ct := att.ContentType
	if ct == "" {
		ct = "application/octet-stream"
	}
	name := mime.QEncoding.Encode("UTF-8", sanitizeHeader(att.Filename))
	fmt.Fprintf(&b, "--%s\r\n", boundary)
	fmt.Fprintf(&b, "Content-Type: %s; name=\"%s\"\r\n", ct, name)
	b.WriteString("Content-Transfer-Encoding: base64\r\n")
	fmt.Fprintf(&b, "Content-Disposition: attachment; filename=\"%s\"\r\n\r\n", name)
	b.WriteString(wrap76(base64.StdEncoding.EncodeToString(att.Data)))
	b.WriteString("\r\n")

	fmt.Fprintf(&b, "--%s--\r\n", boundary)
	return []byte(b.String()), nil
}

func wrap76(s string) string {
	var b strings.Builder
	for len(s) > 76 {
		b.WriteString(s[:76])
		b.WriteString("\r\n")
		s = s[76:]
	}
	b.WriteString(s)
	return b.String()
}
