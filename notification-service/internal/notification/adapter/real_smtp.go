package adapter

import (
	"context"
	"fmt"
	"net/smtp"
	"os"
)

// RealSMTPSender sends actual emails via SMTP (e.g., Gmail, Mailjet SMTP relay).
type RealSMTPSender struct {
	host string
	port string
	user string
	pass string
	from string
	auth smtp.Auth
}

func NewRealSMTPSender() *RealSMTPSender {
	host := os.Getenv("SMTP_HOST")
	user := os.Getenv("SMTP_USER")
	pass := os.Getenv("SMTP_PASS")
	return &RealSMTPSender{
		host: host,
		port: os.Getenv("SMTP_PORT"),
		user: user,
		pass: pass,
		from: os.Getenv("SMTP_FROM"),
		auth: smtp.PlainAuth("", user, pass, host),
	}
}

// Send delivers a plaintext email via SMTP.
func (s *RealSMTPSender) Send(_ context.Context, to, subject, body string) error {
	addr := fmt.Sprintf("%s:%s", s.host, s.port)
	msg := []byte(
		"From: " + s.from + "\r\n" +
			"To: " + to + "\r\n" +
			"Subject: " + subject + "\r\n" +
			"\r\n" +
			body + "\r\n",
	)
	if err := smtp.SendMail(addr, s.auth, s.from, []string{to}, msg); err != nil {
		return fmt.Errorf("smtp.SendMail: %w", err)
	}
	return nil
}
