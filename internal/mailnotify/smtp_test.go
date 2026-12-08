package mailnotify

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
	"time"
)

func TestSMTPConfiguration(t *testing.T) {
	for _, name := range []string{"SMTP_ENABLED", "SMTP_HOST", "SMTP_PORT", "SMTP_FROM", "SMTP_MODERATION_TO", "SMTP_USERNAME", "SMTP_PASSWORD"} {
		t.Setenv(name, "")
	}
	c, e := Environment()
	if e != nil || c.Enabled {
		t.Fatalf("empty settings should disable mail: %v", e)
	}
	t.Setenv("SMTP_ENABLED", "true")
	if _, e = Environment(); e == nil {
		t.Fatal("empty recipient accepted")
	}
	t.Setenv("SMTP_FROM", "notifications@example.invalid")
	t.Setenv("SMTP_MODERATION_TO", "staff@example.invalid")
	c, e = Environment()
	if e != nil || c.Host != "smtp-relay.gmail.com" || c.Port != "587" {
		t.Fatalf("incorrect relay defaults: %v", e)
	}
	t.Setenv("SMTP_USERNAME", "service@example.invalid")
	if _, e = Environment(); e == nil {
		t.Fatal("partial SMTP credentials accepted")
	}
	t.Setenv("SMTP_PASSWORD", "fixture-password")
	t.Setenv("SMTP_FROM", "staff@example.invalid\r\nBcc: different@example.invalid")
	if _, e = Environment(); e == nil {
		t.Fatal("header injection accepted")
	}
}

type conversation struct {
	tls, auth, envelopeBeforeTLS bool
	message                      string
	rcpt                         string
}

func TestVerificationDeliveryIsIndependentFromStaff(t *testing.T) {
	t.Setenv("AUTH_EMAIL_VERIFICATION", "true")
	t.Setenv("SMTP_ENABLED", "false")
	t.Setenv("SMTP_FROM", "from@example.invalid")
	t.Setenv("SMTP_MODERATION_TO", "")
	t.Setenv("SMTP_USERNAME", "")
	t.Setenv("SMTP_PASSWORD", "")
	cfg, err := VerificationEnvironment()
	if err != nil || !cfg.Enabled {
		t.Fatal("verification requires staff email configuration", err)
	}
	staff, err := Environment()
	if err != nil || staff.Enabled {
		t.Fatal("verification enabled staff notices", err)
	}
	host, port, roots, ch := fixtureRelay(t, true)
	cfg.Host, cfg.Port = host, port
	sender := Sender{Config: cfg, roots: roots}
	link := "https://rentsay.example/account/verify#token=test-only"
	if err := sender.SendVerification(context.Background(), "fixture", "tenant@example.invalid", link); err != nil {
		t.Fatal(err)
	}
	received := <-ch
	if !received.tls || received.rcpt != "TO:<tenant@example.invalid>" || !strings.Contains(received.message, link) || strings.Contains(received.message, "moderation queue") {
		t.Fatal("incorrect verification email delivery")
	}
	if err := sender.SendVerification(context.Background(), "fixture", "a@example.invalid\r\nBcc: test@invalid", link); err == nil {
		t.Fatal("invalid recipient accepted")
	}
}

func fixtureRelay(t *testing.T, advertiseTLS bool) (host, port string, roots *x509.CertPool, captured <-chan conversation) {
	t.Helper()
	tlsSource := httptest.NewTLSServer(nil)
	cert := tlsSource.TLS.Certificates[0]
	trust := x509.NewCertPool()
	trust.AddCert(tlsSource.Certificate())
	tlsSource.Close()
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { listener.Close() })
	data := make(chan conversation, 1)
	go func() {
		c := conversation{}
		defer func() { data <- c }()
		conn, e := listener.Accept()
		if e != nil {
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(5 * time.Second))
		fmt.Fprint(conn, "220 fixture.example.invalid\r\n")
		r := bufio.NewReader(conn)
		for {
			line, e := r.ReadString('\n')
			if e != nil {
				return
			}
			line = strings.TrimSpace(line)
			op, rest, _ := strings.Cut(line, " ")
			switch op {
			case "EHLO":
				fmt.Fprint(conn, "250-fixture\r\n")
				if c.tls {
					fmt.Fprint(conn, "250 AUTH PLAIN\r\n")
				} else if advertiseTLS {
					fmt.Fprint(conn, "250 STARTTLS\r\n")
				} else {
					fmt.Fprint(conn, "250 OK\r\n")
				}
			case "STARTTLS":
				fmt.Fprint(conn, "220 Begin TLS\r\n")
				secured := tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
				if e := secured.Handshake(); e != nil {
					return
				}
				conn = secured
				r = bufio.NewReader(conn)
				c.tls = true
			case "AUTH":
				c.auth = true
				c.envelopeBeforeTLS = c.envelopeBeforeTLS || !c.tls
				fmt.Fprint(conn, "235 Authenticated\r\n")
			case "MAIL", "RCPT":
				c.envelopeBeforeTLS = c.envelopeBeforeTLS || !c.tls
				if op == "RCPT" {
					c.rcpt = rest
				}
				fmt.Fprint(conn, "250 OK\r\n")
			case "DATA":
				fmt.Fprint(conn, "354 Continue\r\n")
				b, e := io.ReadAll(textproto.NewReader(r).DotReader())
				if e != nil {
					return
				}
				c.message = string(b)
				fmt.Fprint(conn, "250 Accepted\r\n")
			case "QUIT":
				fmt.Fprint(conn, "221 Closing\r\n")
				return
			default:
				fmt.Fprint(conn, "500 Unsupported\r\n")
			}
		}
	}()
	h, p, _ := net.SplitHostPort(listener.Addr().String())
	return h, p, trust, data
}
func TestSMTPDeliveryOnLoopback(t *testing.T) {
	for _, tc := range []struct {
		name                                  string
		advertises, trusted, authenticate, ok bool
	}{
		{"fixed IP relay", true, true, false, true}, {"authenticated relay", true, true, true, true}, {"no STARTTLS", false, true, true, false}, {"untrusted certificate", true, false, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host, port, roots, ch := fixtureRelay(t, tc.advertises)
			cfg := Config{Enabled: true, Host: host, Port: port, From: "from@example.invalid", To: "staff@example.invalid"}
			if tc.authenticate {
				cfg.Username = "staff@example.invalid"
				cfg.Password = "fixture-password"
			}
			if !tc.trusted {
				roots = x509.NewCertPool()
			}
			s := Sender{Config: cfg, roots: roots}
			e := s.Send(context.Background(), "00000000-0000-0000-0000-000000000123")
			if (e == nil) != tc.ok {
				t.Fatalf("SMTP outcome %v", e)
			}
			c := <-ch
			if c.envelopeBeforeTLS {
				t.Fatal("sensitive SMTP commands sent before TLS")
			}
			if !tc.ok {
				if c.auth || c.message != "" {
					t.Fatal("transmitted without a verified TLS session")
				}
				return
			}
			if !c.tls || c.auth != tc.authenticate || c.rcpt != "TO:<staff@example.invalid>" || !strings.Contains(c.message, "Message-ID: <00000000-0000-0000-0000-000000000123@example.invalid>") || strings.Contains(c.message, cfg.Password) && cfg.Password != "" {
				t.Fatalf("incorrect secured SMTP conversation")
			}
		})
	}
}
