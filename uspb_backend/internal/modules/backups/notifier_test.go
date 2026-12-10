package backups

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/BalangodaUC/uspb_backend/internal/config"
)

func TestNotifier_WebhookSendsJSON(t *testing.T) {
	t.Parallel()

	var (
		mu          sync.Mutex
		gotMethod   string
		gotCT       string
		gotBody     map[string]any
		requestSeen bool
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read webhook body: %v", err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		var parsed map[string]any
		if err := json.Unmarshal(body, &parsed); err != nil {
			t.Errorf("unmarshal webhook JSON: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mu.Lock()
		gotMethod = r.Method
		gotCT = r.Header.Get("Content-Type")
		gotBody = parsed
		requestSeen = true
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	cfg := &config.Config{
		AlertWebhookURL: srv.URL,
	}
	n := NewNotifier(cfg)
	var _ Notifier = n

	if !n.IsConfigured() {
		t.Fatal("IsConfigured() = false, want true")
	}
	if !n.IsWebhookConfigured() {
		t.Fatal("IsWebhookConfigured() = false, want true")
	}
	if n.IsSMTPConfigured() {
		t.Fatal("IsSMTPConfigured() = true, want false")
	}

	if err := n.SendAlert(context.Background(), "Backup stale", "CRITICAL", "No verified backup in 36 hours."); err != nil {
		t.Fatalf("SendAlert() error = %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if !requestSeen {
		t.Fatal("expected webhook request, got none")
	}
	if gotMethod != http.MethodPost {
		t.Errorf("webhook method = %q, want POST", gotMethod)
	}
	if !strings.HasPrefix(gotCT, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", gotCT)
	}
	if gotBody["title"] != "Backup stale" {
		t.Errorf("title = %v, want %q", gotBody["title"], "Backup stale")
	}
	if gotBody["severity"] != "CRITICAL" {
		t.Errorf("severity = %v, want %q", gotBody["severity"], "CRITICAL")
	}
	if gotBody["message"] != "No verified backup in 36 hours." {
		t.Errorf("message = %v, want %q", gotBody["message"], "No verified backup in 36 hours.")
	}
	tsRaw, ok := gotBody["timestamp"].(string)
	if !ok || tsRaw == "" {
		t.Fatalf("timestamp missing or not string: %#v", gotBody["timestamp"])
	}
	ts, err := time.Parse(time.RFC3339, tsRaw)
	if err != nil {
		t.Fatalf("timestamp %q is not valid RFC3339: %v", tsRaw, err)
	}
	if _, offset := ts.Zone(); offset != 5*3600+30*60 {
		t.Errorf("timestamp offset = %d, want Asia/Colombo (+05:30 = 19800)", offset)
	}
}

func TestNotifier_UnconfiguredNoError(t *testing.T) {
	t.Parallel()

	n := NewNotifier(&config.Config{})
	if n.IsConfigured() {
		t.Fatal("IsConfigured() = true, want false")
	}
	if n.IsSMTPConfigured() {
		t.Fatal("IsSMTPConfigured() = true, want false")
	}
	if n.IsWebhookConfigured() {
		t.Fatal("IsWebhookConfigured() = true, want false")
	}
	if err := n.SendAlert(context.Background(), "Test", "INFO", "No channels configured"); err != nil {
		t.Fatalf("SendAlert() when unconfigured returned error %v, want nil no-op", err)
	}

	nilNotifier := NewNotifier(nil)
	if nilNotifier.IsConfigured() {
		t.Fatal("NewNotifier(nil).IsConfigured() = true, want false")
	}
	if err := nilNotifier.SendAlert(context.Background(), "Test", "INFO", "nil cfg"); err != nil {
		t.Fatalf("NewNotifier(nil).SendAlert() returned error %v, want nil", err)
	}
}

func TestNotifier_LoopbackSMTPAndHeaderSanitization(t *testing.T) {
	t.Parallel()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen loopback smtp: %v", err)
	}
	defer ln.Close()

	var (
		mu      sync.Mutex
		rawData string
	)
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		reader := bufio.NewReader(conn)
		write := func(line string) {
			_, _ = io.WriteString(conn, line+"\r\n")
		}
		write("220 127.0.0.1 ESMTP mock")
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			upper := strings.ToUpper(line)
			switch {
			case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
				write("250-127.0.0.1")
				write("250 SIZE 10485760")
			case strings.HasPrefix(upper, "MAIL FROM:"):
				write("250 OK")
			case strings.HasPrefix(upper, "RCPT TO:"):
				write("250 OK")
			case upper == "DATA":
				write("354 End data with <CR><LF>.<CR><LF>")
				var sb strings.Builder
				for {
					dl, err := reader.ReadString('\n')
					if err != nil {
						return
					}
					if dl == ".\r\n" || dl == ".\n" {
						break
					}
					sb.WriteString(dl)
				}
				mu.Lock()
				rawData = sb.String()
				mu.Unlock()
				write("250 Queued")
			case upper == "QUIT":
				write("221 Bye")
				return
			default:
				write("250 OK")
			}
		}
	}()

	host, portStr, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatalf("split addr: %v", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("parse port: %v", err)
	}

	n := NewNotifier(&config.Config{
		SMTPHost:       host,
		SMTPPort:       port,
		AlertEmailFrom: "alerts@balangoda.gov.lk",
		AlertEmailTo:   []string{"admin@balangoda.gov.lk"},
	})
	if !n.IsSMTPConfigured() || !n.IsConfigured() {
		t.Fatal("expected SMTP notifier to be configured")
	}

	err = n.SendAlert(context.Background(), "Backup failed\r\nBcc: evil@example.com", "HIGH\r\nX-Injected: 1", "Disk nearly full")
	if err != nil {
		t.Fatalf("SendAlert() SMTP error = %v", err)
	}
	<-done

	mu.Lock()
	defer mu.Unlock()
	headerSection, bodySection, found := strings.Cut(rawData, "\r\n\r\n")
	if !found {
		t.Fatalf("SMTP data missing header/body separator: %q", rawData)
	}
	if strings.Contains(headerSection, "\nBcc:") || strings.Contains(headerSection, "\nX-Injected:") {
		t.Fatalf("CRLF header injection occurred in headers:\n%s", headerSection)
	}
	if !strings.Contains(headerSection, "Subject: [USPB HIGH X-Injected: 1] Backup failed Bcc: evil@example.com") {
		t.Errorf("unexpected sanitized Subject in headers:\n%s", headerSection)
	}
	if !strings.Contains(bodySection, "Disk nearly full") {
		t.Errorf("SMTP body missing message:\n%s", bodySection)
	}
}

func TestNotifier_RefusesPlainSMTPForNonLoopback(t *testing.T) {
	t.Parallel()

	if !isLoopbackHost("localhost") || !isLoopbackHost("127.0.0.1") || !isLoopbackHost("::1") {
		t.Error("expected loopback hosts to be recognized")
	}
	if isLoopbackHost("smtp.example.com") || isLoopbackHost("mail.balangoda.gov.lk") {
		t.Error("non-loopback host misclassified as loopback")
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen fake non-loopback smtp: %v", err)
	}
	defer ln.Close()

	var (
		mu          sync.Mutex
		sawMailCmd  bool
		sawStartTLS bool
	)
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()

		reader := bufio.NewReader(conn)
		write := func(line string) {
			_, _ = io.WriteString(conn, line+"\r\n")
		}
		write("220 smtp.example.com ESMTP mock-no-tls")
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			upper := strings.ToUpper(strings.TrimRight(line, "\r\n"))
			switch {
			case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
				write("250-smtp.example.com")
				write("250 SIZE 10485760")
			case strings.HasPrefix(upper, "STARTTLS"):
				mu.Lock()
				sawStartTLS = true
				mu.Unlock()
				write("502 Not implemented")
			case strings.HasPrefix(upper, "MAIL FROM:"), strings.HasPrefix(upper, "RCPT TO:"), upper == "DATA":
				mu.Lock()
				sawMailCmd = true
				mu.Unlock()
				write("500 Should never reach")
			case upper == "QUIT":
				write("221 Bye")
				return
			default:
				write("250 OK")
			}
		}
	}()

	n := NewNotifier(&config.Config{
		SMTPHost:       "smtp.example.com",
		SMTPPort:       587,
		SMTPUser:       "alerts",
		SMTPPassword:   "super-secret-smtp-pass",
		AlertEmailFrom: "alerts@balangoda.gov.lk",
		AlertEmailTo:   []string{"admin@balangoda.gov.lk"},
	})
	n.dialFn = func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, ln.Addr().String())
	}

	err = n.SendAlert(context.Background(), "Test", "CRITICAL", "Must refuse plain SMTP")
	<-done

	if err == nil {
		t.Fatal("SendAlert() to non-loopback plain SMTP succeeded, want refusal error")
	}
	if !strings.Contains(err.Error(), "refusing unencrypted plain SMTP") {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(err.Error(), "super-secret-smtp-pass") {
		t.Fatalf("SMTP error leaked password: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if sawStartTLS {
		t.Error("client unexpectedly attempted STARTTLS when server did not advertise it")
	}
	if sawMailCmd {
		t.Error("client sent MAIL/RCPT/DATA over refused unencrypted non-loopback SMTP")
	}
}

func TestNotifier_WebhookNon2xxDoesNotLeakSecretURL(t *testing.T) {
	t.Parallel()

	const token = "WEBHOOK_SECRET_TOKEN_987654"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	n := NewNotifier(&config.Config{
		AlertWebhookURL: srv.URL + "/hook?token=" + token,
	})
	err := n.SendAlert(context.Background(), "Alert", "WARNING", "msg")
	if err == nil {
		t.Fatal("expected error for 502 webhook response")
	}
	if !strings.Contains(err.Error(), "502") {
		t.Errorf("expected status 502 in error, got %q", err.Error())
	}
	if strings.Contains(err.Error(), token) {
		t.Errorf("webhook error leaked secret token: %q", err.Error())
	}
}
