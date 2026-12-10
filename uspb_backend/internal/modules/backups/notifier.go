package backups

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/BalangodaUC/uspb_backend/internal/config"
)

const (
	notifierWebhookTimeout = 10 * time.Second
	notifierSMTPTimeout    = 15 * time.Second
	smtpImplicitTLSPort    = 465
)

// ErrNotifierNotConfigured is returned by explicit test-alert flows when no channel is configured.
var ErrNotifierNotConfigured = errors.New("no alert channel (SMTP or webhook) is configured")

// Notifier dispatches operational backup alerts via SMTP and/or JSON webhook.
type Notifier interface {
	SendAlert(ctx context.Context, title, severity, message string) error
	IsConfigured() bool
	IsSMTPConfigured() bool
	IsWebhookConfigured() bool
}

// DefaultNotifier sends backup alerts using pure-Go net/smtp and net/http.
type DefaultNotifier struct {
	smtpHost     string
	smtpPort     int
	smtpUser     string
	smtpPassword string
	emailFrom    string
	emailTo      []string
	webhookURL   string
	httpClient   *http.Client
	dialFn       func(ctx context.Context, network, addr string) (net.Conn, error)
	nowFn        func() time.Time
}

var _ Notifier = (*DefaultNotifier)(nil)

// NewNotifier creates a DefaultNotifier from runtime configuration.
// Passing nil returns a safe unconfigured notifier.
func NewNotifier(cfg *config.Config) *DefaultNotifier {
	n := &DefaultNotifier{
		httpClient: &http.Client{
			Timeout: notifierWebhookTimeout,
			Transport: &http.Transport{
				Proxy: http.ProxyFromEnvironment,
				DialContext: (&net.Dialer{
					Timeout: 5 * time.Second,
				}).DialContext,
				TLSHandshakeTimeout: 5 * time.Second,
			},
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		nowFn: time.Now,
	}
	if cfg == nil {
		return n
	}

	n.smtpHost = strings.TrimSpace(cfg.SMTPHost)
	n.smtpPort = cfg.SMTPPort
	n.smtpUser = strings.TrimSpace(cfg.SMTPUser)
	n.smtpPassword = cfg.SMTPPassword
	n.emailFrom = strings.TrimSpace(cfg.AlertEmailFrom)
	n.webhookURL = strings.TrimSpace(cfg.AlertWebhookURL)

	for _, recipient := range cfg.AlertEmailTo {
		if trimmed := strings.TrimSpace(recipient); trimmed != "" {
			n.emailTo = append(n.emailTo, trimmed)
		}
	}
	return n
}

// IsSMTPConfigured reports whether the minimum SMTP settings are present.
func (n *DefaultNotifier) IsSMTPConfigured() bool {
	return n.smtpHost != "" && n.smtpPort > 0 && n.emailFrom != "" && len(n.emailTo) > 0
}

// IsWebhookConfigured reports whether a webhook URL is configured.
func (n *DefaultNotifier) IsWebhookConfigured() bool {
	return n.webhookURL != ""
}

// IsConfigured reports whether at least one alert channel (SMTP or webhook) is configured.
func (n *DefaultNotifier) IsConfigured() bool {
	return n.IsSMTPConfigured() || n.IsWebhookConfigured()
}

// SendAlert delivers an alert to all configured channels.
// When neither SMTP nor webhook is configured, it returns nil as a silent no-op so
// background health checks remain quiet in unconfigured environments.
func (n *DefaultNotifier) SendAlert(ctx context.Context, title, severity, message string) error {
	if !n.IsConfigured() {
		return nil
	}

	var errs []error
	if n.IsSMTPConfigured() {
		if err := n.sendSMTP(ctx, title, severity, message); err != nil {
			errs = append(errs, err)
		}
	}
	if n.IsWebhookConfigured() {
		if err := n.sendWebhook(ctx, title, severity, message); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

type webhookAlertPayload struct {
	Title     string `json:"title"`
	Severity  string `json:"severity"`
	Message   string `json:"message"`
	Timestamp string `json:"timestamp"`
}

func (n *DefaultNotifier) sendWebhook(ctx context.Context, title, severity, message string) error {
	u, err := url.Parse(n.webhookURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("webhook alert URL is invalid (expected http or https URL with host)")
	}

	payload := webhookAlertPayload{
		Title:     title,
		Severity:  severity,
		Message:   message,
		Timestamp: n.nowFn().In(asiaColomboLocation()).Format(time.RFC3339),
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal webhook alert payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.webhookURL, bytes.NewReader(body))
	if err != nil {
		return errors.New("failed to construct webhook alert request")
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := n.httpClient.Do(req)
	if err != nil {
		// Avoid surfacing raw URL query strings/tokens inside net/http *url.Error.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			return fmt.Errorf("webhook alert delivery failed: %w", urlErr.Err)
		}
		return fmt.Errorf("webhook alert delivery failed: %w", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 16*1024))
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook alert returned HTTP status %d", resp.StatusCode)
	}
	return nil
}

func (n *DefaultNotifier) sendSMTP(ctx context.Context, title, severity, message string) error {
	fromAddr, err := mail.ParseAddress(sanitizeHeaderValue(n.emailFrom))
	if err != nil {
		return fmt.Errorf("invalid ALERT_EMAIL_FROM address: %w", err)
	}

	toHeaders := make([]string, 0, len(n.emailTo))
	toEnvelopes := make([]string, 0, len(n.emailTo))
	for _, raw := range n.emailTo {
		sanitized := sanitizeHeaderValue(raw)
		parsed, err := mail.ParseAddress(sanitized)
		if err != nil {
			return fmt.Errorf("invalid ALERT_EMAIL_TO address: %w", err)
		}
		toHeaders = append(toHeaders, sanitized)
		toEnvelopes = append(toEnvelopes, parsed.Address)
	}

	smtpCtx, cancel := context.WithTimeout(ctx, notifierSMTPTimeout)
	defer cancel()

	addr := net.JoinHostPort(n.smtpHost, strconv.Itoa(n.smtpPort))
	dialer := &net.Dialer{Timeout: notifierSMTPTimeout}
	tlsCfg := &tls.Config{
		ServerName: n.smtpHost,
		MinVersion: tls.VersionTLS12,
	}

	var conn net.Conn
	usedTLS := false
	if n.smtpPort == smtpImplicitTLSPort {
		tlsDialer := &tls.Dialer{NetDialer: dialer, Config: tlsCfg}
		conn, err = tlsDialer.DialContext(smtpCtx, "tcp", addr)
		if err != nil {
			return fmt.Errorf("SMTP TLS dial failed: %w", err)
		}
		usedTLS = true
	} else {
		dialContext := dialer.DialContext
		if n.dialFn != nil {
			dialContext = n.dialFn
		}
		conn, err = dialContext(smtpCtx, "tcp", addr)
		if err != nil {
			return fmt.Errorf("SMTP dial failed: %w", err)
		}
	}
	defer conn.Close()

	if deadline, ok := smtpCtx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}

	client, err := smtp.NewClient(conn, n.smtpHost)
	if err != nil {
		return fmt.Errorf("SMTP client init failed: %w", err)
	}
	defer client.Close()

	if !usedTLS {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(tlsCfg); err != nil {
				return fmt.Errorf("SMTP STARTTLS failed: %w", err)
			}
		} else if !isLoopbackHost(n.smtpHost) {
			return errors.New("refusing unencrypted plain SMTP connection to non-loopback host")
		}
	}

	if n.smtpUser != "" || n.smtpPassword != "" {
		if ok, _ := client.Extension("AUTH"); !ok {
			return errors.New("SMTP server does not advertise AUTH")
		}
		auth := smtp.PlainAuth("", n.smtpUser, n.smtpPassword, n.smtpHost)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("SMTP authentication failed: %w", err)
		}
	}

	if err := client.Mail(fromAddr.Address); err != nil {
		return fmt.Errorf("SMTP MAIL FROM failed: %w", err)
	}
	for _, rcpt := range toEnvelopes {
		if err := client.Rcpt(rcpt); err != nil {
			return fmt.Errorf("SMTP RCPT TO failed: %w", err)
		}
	}

	wc, err := client.Data()
	if err != nil {
		return fmt.Errorf("SMTP DATA command failed: %w", err)
	}

	msg := formatAlertEmail(fromAddr.String(), toHeaders, title, severity, message, n.nowFn().In(asiaColomboLocation()))
	if _, err := wc.Write(msg); err != nil {
		_ = wc.Close()
		return fmt.Errorf("SMTP write message failed: %w", err)
	}
	if err := wc.Close(); err != nil {
		return fmt.Errorf("SMTP finalize message failed: %w", err)
	}
	_ = client.Quit()
	return nil
}

func formatAlertEmail(from string, to []string, title, severity, message string, now time.Time) []byte {
	safeFrom := sanitizeHeaderValue(from)
	safeTitle := sanitizeHeaderValue(title)
	safeSeverity := sanitizeHeaderValue(severity)
	if safeSeverity == "" {
		safeSeverity = "INFO"
	}

	safeTo := make([]string, len(to))
	for i, recipient := range to {
		safeTo[i] = sanitizeHeaderValue(recipient)
	}

	normalizedBody := strings.ReplaceAll(message, "\r\n", "\n")
	normalizedBody = strings.ReplaceAll(normalizedBody, "\r", "\n")
	normalizedBody = strings.ReplaceAll(normalizedBody, "\n", "\r\n")

	var sb strings.Builder
	sb.WriteString("From: " + safeFrom + "\r\n")
	sb.WriteString("To: " + strings.Join(safeTo, ", ") + "\r\n")
	sb.WriteString("Subject: [USPB " + safeSeverity + "] " + safeTitle + "\r\n")
	sb.WriteString("Date: " + now.Format(time.RFC1123Z) + "\r\n")
	sb.WriteString("MIME-Version: 1.0\r\n")
	sb.WriteString("Content-Type: text/plain; charset=\"utf-8\"\r\n")
	sb.WriteString("\r\n")
	sb.WriteString("Severity: " + safeSeverity + "\r\n")
	sb.WriteString("Timestamp: " + now.Format(time.RFC3339) + "\r\n")
	sb.WriteString("Alert: " + safeTitle + "\r\n")
	sb.WriteString("\r\n")
	sb.WriteString(normalizedBody + "\r\n")
	return []byte(sb.String())
}

func sanitizeHeaderValue(v string) string {
	v = strings.ReplaceAll(v, "\x00", "")
	v = strings.ReplaceAll(v, "\r", " ")
	v = strings.ReplaceAll(v, "\n", " ")
	return strings.Join(strings.Fields(v), " ")
}

func isLoopbackHost(host string) bool {
	h := strings.TrimSpace(strings.Trim(host, "[]"))
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}
