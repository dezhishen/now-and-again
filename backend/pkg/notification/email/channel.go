// Package email implements the built-in email notification channel plugin.
package email

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"

	"github.com/dezhishen/now-and-again/backend/pkg/notification"
)

const Name = "email"

// SendMailFunc matches smtp.SendMail so tests can inject a fake sender.
type SendMailFunc func(addr string, auth smtp.Auth, from string, to []string, msg []byte) error

// Config is the decoded SMTP configuration for the email channel.
type Config struct {
	SMTPHost string `json:"smtp_host"`
	SMTPPort int    `json:"smtp_port"`
	Username string `json:"username"`
	Password string `json:"password"`
	From     string `json:"from"`
	To       string `json:"to"`
}

// Channel sends UTF-8 plain text notifications via SMTP.
type Channel struct {
	sendMail SendMailFunc
}

// NewChannel returns an email channel using net/smtp.
func NewChannel() *Channel {
	return &Channel{sendMail: smtp.SendMail}
}

// NewChannelWithSender returns an email channel with an injected sender.
func NewChannelWithSender(sendMail SendMailFunc) *Channel {
	return &Channel{sendMail: sendMail}
}

func init() {
	notification.Register(NewChannel())
}

func (c *Channel) Name() string { return Name }

func (c *Channel) DisplayName() string { return "邮件" }

func (c *Channel) Description() string { return "通过 SMTP 发送纯文本邮件通知" }

func (c *Channel) ConfigSchema() []notification.ConfigField {
	return []notification.ConfigField{
		{
			Key:         "smtp_host",
			Label:       "SMTP 服务器",
			Type:        "text",
			Required:    true,
			Placeholder: "smtp.example.com",
			Description: "SMTP 服务器地址",
		},
		{
			Key:         "smtp_port",
			Label:       "SMTP 端口",
			Type:        "number",
			Required:    true,
			Default:     "587",
			Description: "SMTP 端口，范围 1-65535",
		},
		{
			Key:         "username",
			Label:       "用户名",
			Type:        "text",
			Description: "SMTP 认证用户名，可选（需与密码成对配置）",
		},
		{
			Key:         "password",
			Label:       "密码",
			Type:        "password",
			Description: "SMTP 认证密码，可选（需与用户名成对配置）",
		},
		{
			Key:         "from",
			Label:       "发件人",
			Type:        "email",
			Required:    true,
			Placeholder: "noreply@example.com",
			Description: "发件人邮箱地址",
		},
		{
			Key:         "to",
			Label:       "收件人",
			Type:        "text",
			Required:    true,
			Placeholder: "user@example.com, other@example.com",
			Description: "收件人邮箱，多个地址用逗号、分号或空白分隔",
		},
	}
}

type rawConfig struct {
	SMTPHost string `json:"smtp_host"`
	SMTPPort any    `json:"smtp_port"`
	Username string `json:"username"`
	Password string `json:"password"`
	From     string `json:"from"`
	To       string `json:"to"`
}

func decodeConfig(config map[string]any) (Config, error) {
	if config == nil {
		return Config{}, errors.New("email config is required")
	}
	data, err := json.Marshal(config)
	if err != nil {
		return Config{}, fmt.Errorf("invalid email config: %w", err)
	}
	var raw rawConfig
	if err := json.Unmarshal(data, &raw); err != nil {
		return Config{}, fmt.Errorf("invalid email config: %w", err)
	}
	cfg := Config{
		SMTPHost: strings.TrimSpace(raw.SMTPHost),
		Username: strings.TrimSpace(raw.Username),
		Password: raw.Password,
		From:     strings.TrimSpace(raw.From),
		To:       strings.TrimSpace(raw.To),
	}
	port, present, err := parsePort(raw.SMTPPort)
	if err != nil {
		return Config{}, err
	}
	if !present {
		port = 587
	}
	cfg.SMTPPort = port
	return cfg, nil
}

func parsePort(value any) (int, bool, error) {
	if value == nil {
		return 0, false, nil
	}
	switch v := value.(type) {
	case float64:
		if v != float64(int(v)) {
			return 0, true, errors.New("smtp_port must be an integer")
		}
		return int(v), true, nil
	case int:
		return v, true, nil
	case int64:
		return int(v), true, nil
	case json.Number:
		n, err := v.Int64()
		if err != nil {
			return 0, true, errors.New("smtp_port must be an integer")
		}
		return int(n), true, nil
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return 0, true, errors.New("smtp_port is invalid")
		}
		n, err := strconv.Atoi(trimmed)
		if err != nil {
			return 0, true, errors.New("smtp_port must be an integer")
		}
		return n, true, nil
	default:
		return 0, true, errors.New("smtp_port must be an integer")
	}
}

func validateRecipientAddress(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("email address is empty")
	}
	addr, err := mail.ParseAddress(trimmed)
	if err != nil || addr.Address == "" || !strings.Contains(addr.Address, "@") {
		return "", fmt.Errorf("invalid email address: %s", raw)
	}
	return addr.Address, nil
}

func splitRecipients(raw string) ([]string, error) {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		switch r {
		case ',', ';', ' ', '\t', '\r', '\n':
			return true
		default:
			return false
		}
	})
	if len(parts) == 0 {
		return nil, errors.New("at least one recipient is required")
	}
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		addr, err := validateRecipientAddress(part)
		if err != nil {
			return nil, err
		}
		result = append(result, addr)
	}
	return result, nil
}

func validateConfig(cfg Config) ([]string, error) {
	if cfg.SMTPHost == "" {
		return nil, errors.New("smtp_host is required")
	}
	if cfg.SMTPPort < 1 || cfg.SMTPPort > 65535 {
		return nil, errors.New("smtp_port must be between 1 and 65535")
	}
	if _, err := validateRecipientAddress(cfg.From); err != nil {
		return nil, fmt.Errorf("from: %w", err)
	}
	recipients, err := splitRecipients(cfg.To)
	if err != nil {
		return nil, fmt.Errorf("to: %w", err)
	}
	if (cfg.Username == "") != (cfg.Password == "") {
		return nil, errors.New("username and password must be provided together or both omitted")
	}
	return recipients, nil
}

// ValidateConfig implements notification.Channel.
func (c *Channel) ValidateConfig(config map[string]any) error {
	cfg, err := decodeConfig(config)
	if err != nil {
		return err
	}
	_, err = validateConfig(cfg)
	return err
}

// Send implements notification.Channel.
func (c *Channel) Send(ctx context.Context, message notification.Message, config map[string]any) error {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	cfg, err := decodeConfig(config)
	if err != nil {
		return err
	}
	recipients, err := validateConfig(cfg)
	if err != nil {
		return err
	}
	if len(message.Recipients) > 0 {
		recipients, err = audienceRecipients(message.Recipients)
		if err != nil {
			return err
		}
	}
	sender := c.sendMail
	if sender == nil {
		sender = smtp.SendMail
	}
	var auth smtp.Auth
	if cfg.Username != "" {
		auth = smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.SMTPHost)
	}
	addr := net.JoinHostPort(cfg.SMTPHost, strconv.Itoa(cfg.SMTPPort))
	raw := buildMessage(cfg, recipients, message)
	return sender(addr, auth, cfg.From, recipients, raw)
}

func audienceRecipients(recipients []notification.Recipient) ([]string, error) {
	result := make([]string, 0, len(recipients))
	seen := make(map[string]struct{}, len(recipients))
	for _, recipient := range recipients {
		raw := strings.TrimSpace(recipient.Email)
		if raw == "" {
			continue
		}
		addr, err := validateRecipientAddress(raw)
		if err != nil {
			return nil, fmt.Errorf("recipient email: %w", err)
		}
		if _, duplicate := seen[addr]; duplicate {
			continue
		}
		seen[addr] = struct{}{}
		result = append(result, addr)
	}
	if len(result) == 0 {
		return nil, errors.New("no recipient email addresses")
	}
	return result, nil
}

func buildMessage(cfg Config, recipients []string, message notification.Message) []byte {
	var b strings.Builder
	b.WriteString("From: ")
	b.WriteString(cfg.From)
	b.WriteString("\r\n")
	b.WriteString("To: ")
	b.WriteString(strings.Join(recipients, ", "))
	b.WriteString("\r\n")
	b.WriteString("Subject: ")
	b.WriteString(mime.BEncoding.Encode("UTF-8", message.Title))
	b.WriteString("\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("Content-Transfer-Encoding: 8bit\r\n")
	b.WriteString("\r\n")
	b.WriteString(message.Content)
	return []byte(b.String())
}
