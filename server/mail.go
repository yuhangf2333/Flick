package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
)

type mailer interface {
	sendCode(ctx context.Context, to, code string) error
}

// resendMailer sends through Resend's HTTP API (3,000 free emails a month).
type resendMailer struct {
	key, from string
	client    *http.Client
}

func (m resendMailer) sendCode(ctx context.Context, to, code string) error {
	body, _ := json.Marshal(map[string]any{
		"from":    m.from,
		"to":      []string{to},
		"subject": fmt.Sprintf("%s 是你的刷词登录验证码", code),
		"text":    fmt.Sprintf("你的刷词登录验证码是 %s，10 分钟内有效。\n\n如果不是你本人操作，忽略这封邮件即可。\n", code),
		"html": fmt.Sprintf(`<p>你的刷词登录验证码是</p><p style="font-size:28px;font-weight:600;letter-spacing:6px">%s</p>`+
			`<p>10 分钟内有效。如果不是你本人操作，忽略这封邮件即可。</p>`, code),
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+m.key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := m.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("resend: %s: %s", resp.Status, msg)
	}
	return nil
}

// logMailer prints codes to the log. Only for local development.
type logMailer struct{}

func (logMailer) sendCode(_ context.Context, to, code string) error {
	slog.Warn("DEV MAIL: login code", "to", to, "code", code)
	return nil
}
