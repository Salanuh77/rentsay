// Package mailnotify delivers opt-in moderation notices to a single configured staff mailbox.
package mailnotify

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Enabled                                  bool
	Host, Port, From, To, Username, Password string
}

func Environment() (Config, error) {
	return environment("SMTP_ENABLED", true)
}
func VerificationEnvironment() (Config, error) { return environment("AUTH_EMAIL_VERIFICATION", false) }
func environment(flagName string, staff bool) (Config, error) {
	c := Config{Host: os.Getenv("SMTP_HOST"), Port: os.Getenv("SMTP_PORT"), From: os.Getenv("SMTP_FROM"), To: os.Getenv("SMTP_MODERATION_TO"), Username: os.Getenv("SMTP_USERNAME"), Password: os.Getenv("SMTP_PASSWORD")}
	raw := os.Getenv(flagName)
	if raw != "" {
		flag, err := strconv.ParseBool(raw)
		if err != nil {
			return c, fmt.Errorf("%s must be true or false", flagName)
		}
		c.Enabled = flag
	}
	if !c.Enabled {
		return c, nil
	}
	if c.Host == "" {
		c.Host = "smtp-relay.gmail.com"
	}
	if c.Port == "" {
		c.Port = "587"
	}
	if strings.ContainsAny(c.Host, " \t\r\n/@") || strings.TrimSpace(c.Host) == "" {
		return c, fmt.Errorf("invalid SMTP_HOST")
	}
	n, e := strconv.Atoi(c.Port)
	if e != nil || n < 1 || n > 65535 {
		return c, fmt.Errorf("invalid SMTP_PORT")
	}
	if !validMailbox(c.From) || (staff && !validMailbox(c.To)) {
		return c, fmt.Errorf("a required SMTP mailbox must be one ASCII address")
	}
	if (c.Username == "") != (c.Password == "") {
		return c, fmt.Errorf("provide both SMTP_USERNAME and SMTP_PASSWORD or leave both empty for IP relay")
	}
	return c, nil
}
func validMailbox(v string) bool {
	a, e := mail.ParseAddress(v)
	return e == nil && a.Address == v && a.Name == "" && !strings.ContainsAny(v, "\r\n<>") && strings.IndexFunc(v, func(r rune) bool { return r > 127 }) < 0
}
func (c Config) routeKey() string {
	if !c.Enabled {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(c.From+"\x00"+c.To)))
}

type Sender struct {
	Config Config
	roots  *x509.CertPool
}

func (s Sender) Send(ctx context.Context, id string) error {
	return s.deliver(ctx, id, s.Config.To, "New moderation submission", "A submission has entered the moderation queue. Open your staff workspace to review pending items.")
}
func (s Sender) SendVerification(ctx context.Context, id, recipient, link string) error {
	return s.deliver(ctx, id, recipient, "Verify your RentSay email", "Open this link while signed in to your RentSay account, then choose Verify email. The link expires within 24 hours.\r\n\r\n"+link+"\r\n\r\nIf you did not request this message, you can ignore it.")
}
func (s Sender) deliver(ctx context.Context, id, recipient, subject, body string) error {
	c := s.Config
	if !validMailbox(recipient) || !validMailbox(c.From) || strings.ContainsAny(id, "\r\n<>") {
		return fmt.Errorf("invalid mail envelope")
	}
	if !c.Enabled {
		return fmt.Errorf("SMTP disabled")
	}
	endpoint := net.JoinHostPort(c.Host, c.Port)
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	raw, e := (&net.Dialer{}).DialContext(ctx, "tcp", endpoint)
	if e != nil {
		return e
	}
	defer raw.Close()
	deadline, _ := ctx.Deadline()
	if e = raw.SetDeadline(deadline); e != nil {
		return e
	}
	stop := context.AfterFunc(ctx, func() { raw.Close() })
	defer stop()
	client, e := smtp.NewClient(raw, c.Host)
	if e != nil {
		return e
	}
	defer client.Close()
	domain := c.From[strings.LastIndexByte(c.From, '@')+1:]
	if e = client.Hello(domain); e != nil {
		return e
	}
	if yes, _ := client.Extension("STARTTLS"); !yes {
		return fmt.Errorf("SMTP server did not advertise STARTTLS")
	}
	if e = client.StartTLS(&tls.Config{ServerName: c.Host, RootCAs: s.roots, MinVersion: tls.VersionTLS12}); e != nil {
		return e
	}
	if c.Username != "" {
		if e = client.Auth(smtp.PlainAuth("", c.Username, c.Password, c.Host)); e != nil {
			return e
		}
	}
	if e = client.Mail(c.From); e != nil {
		return e
	}
	if e = client.Rcpt(recipient); e != nil {
		return e
	}
	writer, e := client.Data()
	if e != nil {
		return e
	}
	message := "From: " + c.From + "\r\nTo: " + recipient + "\r\nDate: " + time.Now().UTC().Format(time.RFC1123Z) + "\r\nMessage-ID: <" + id + "@" + domain + ">\r\nSubject: " + subject + "\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=us-ascii\r\nAuto-Submitted: auto-generated\r\n\r\n" + body + "\r\n"
	if _, e = writer.Write([]byte(message)); e != nil {
		return e
	}
	if e = writer.Close(); e != nil {
		return e
	}
	// DATA acceptance is the delivery boundary, even if the peer closes before QUIT.
	_ = client.Quit()
	return nil
}
