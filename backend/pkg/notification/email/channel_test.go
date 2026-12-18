package email

import (
	"context"
	"errors"
	"mime"
	"net/smtp"
	"strings"
	"testing"

	"github.com/dezhishen/now-and-again/backend/pkg/notification"
)

func validConfigMap() map[string]any {
	return map[string]any{
		"smtp_host": "smtp.example.com",
		"smtp_port": 587,
		"username":  "user",
		"password":  "pass",
		"from":      "sender@example.com",
		"to":        "a@example.com, b@example.com; c@example.com",
	}
}

func TestChannel_MetadataAndSchema(t *testing.T) {
	ch := NewChannel()
	if ch.Name() != Name || Name != "email" {
		t.Fatalf("name = %q, want email", ch.Name())
	}
	if ch.DisplayName() == "" || ch.Description() == "" {
		t.Fatal("display name/description should not be empty")
	}
	schema := ch.ConfigSchema()
	fields := map[string]notification.ConfigField{}
	for _, field := range schema {
		fields[field.Key] = field
	}
	for _, key := range []string{"smtp_host", "smtp_port", "username", "password", "from", "to"} {
		if _, ok := fields[key]; !ok {
			t.Errorf("schema missing field %q", key)
		}
	}
	if !fields["smtp_host"].Required || !fields["from"].Required || !fields["to"].Required {
		t.Errorf("host/from/to should be required: %+v", fields)
	}
	if fields["smtp_port"].Default != "587" || fields["password"].Type != "password" {
		t.Errorf("schema defaults/types unexpected: port=%+v password=%+v", fields["smtp_port"], fields["password"])
	}
}

func TestChannel_ValidateConfig(t *testing.T) {
	ch := NewChannel()
	if err := ch.ValidateConfig(validConfigMap()); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	withoutAuth := validConfigMap()
	delete(withoutAuth, "username")
	delete(withoutAuth, "password")
	if err := ch.ValidateConfig(withoutAuth); err != nil {
		t.Fatalf("config without credentials should be valid: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"empty host", func(c map[string]any) { c["smtp_host"] = " " }},
		{"port zero", func(c map[string]any) { c["smtp_port"] = 0 }},
		{"port too large", func(c map[string]any) { c["smtp_port"] = 65536 }},
		{"invalid from", func(c map[string]any) { c["from"] = "not-an-email" }},
		{"empty to", func(c map[string]any) { c["to"] = "" }},
		{"invalid to", func(c map[string]any) { c["to"] = "a@example.com, bad" }},
		{"username without password", func(c map[string]any) { delete(c, "password") }},
		{"password without username", func(c map[string]any) { delete(c, "username") }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validConfigMap()
			tc.mutate(cfg)
			if err := ch.ValidateConfig(cfg); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestChannel_Send(t *testing.T) {
	var gotAddr, gotFrom string
	var gotAuth smtp.Auth
	var gotTo []string
	var gotMsg []byte
	ch := NewChannel()
	ch.sendMail = func(addr string, auth smtp.Auth, from string, to []string, msg []byte) error {
		gotAddr, gotAuth, gotFrom, gotTo, gotMsg = addr, auth, from, to, msg
		return nil
	}
	msg := notification.Message{Title: "任务提醒", Content: "这是一条测试通知\n第二行"}
	if err := ch.Send(context.Background(), msg, validConfigMap()); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if gotAddr != "smtp.example.com:587" {
		t.Errorf("addr = %q", gotAddr)
	}
	if gotAuth == nil {
		t.Error("expected PlainAuth when credentials are configured")
	}
	if gotFrom != "sender@example.com" {
		t.Errorf("from = %q", gotFrom)
	}
	if len(gotTo) != 3 || gotTo[0] != "a@example.com" || gotTo[1] != "b@example.com" || gotTo[2] != "c@example.com" {
		t.Errorf("to = %v", gotTo)
	}
	raw := string(gotMsg)
	if !strings.Contains(raw, "From: sender@example.com") || !strings.Contains(raw, "To: a@example.com, b@example.com, c@example.com") {
		t.Errorf("message headers missing: %s", raw)
	}
	if !strings.Contains(raw, "Content-Type: text/plain; charset=UTF-8") || !strings.Contains(raw, "这是一条测试通知") {
		t.Errorf("message body/header encoding missing: %s", raw)
	}
	var subject string
	for _, line := range strings.Split(raw, "\r\n") {
		if strings.HasPrefix(line, "Subject: ") {
			decoded, err := new(mime.WordDecoder).DecodeHeader(strings.TrimSpace(strings.TrimPrefix(line, "Subject: ")))
			if err != nil {
				t.Fatalf("decode subject: %v", err)
			}
			subject = decoded
			break
		}
	}
	if subject != msg.Title {
		t.Errorf("subject = %q, want %q", subject, msg.Title)
	}

	withoutAuth := validConfigMap()
	delete(withoutAuth, "username")
	delete(withoutAuth, "password")
	if err := ch.Send(context.Background(), msg, withoutAuth); err != nil {
		t.Fatalf("Send without auth: %v", err)
	}
	if gotAuth != nil {
		t.Error("auth should be nil when credentials are empty")
	}
}

func TestChannel_SendPropagatesErrorsAndRejectsInvalidConfig(t *testing.T) {
	called := false
	ch := NewChannel()
	ch.sendMail = func(string, smtp.Auth, string, []string, []byte) error {
		called = true
		return errors.New("smtp failed")
	}
	cfg := validConfigMap()
	cfg["smtp_host"] = ""
	if err := ch.Send(context.Background(), notification.Message{Title: "x"}, cfg); err == nil {
		t.Fatal("invalid config should fail send")
	}
	if called {
		t.Fatal("sender should not be called for invalid config")
	}
	cfg = validConfigMap()
	if err := ch.Send(context.Background(), notification.Message{Title: "x"}, cfg); err == nil || !strings.Contains(err.Error(), "smtp failed") {
		t.Fatalf("send error = %v", err)
	}
	if !called {
		t.Fatal("sender should be called")
	}
}

func TestChannel_SendWithAudienceRecipients(t *testing.T) {
	var gotTo []string
	var gotMsg []byte
	calls := 0
	ch := NewChannel()
	ch.sendMail = func(_ string, _ smtp.Auth, _ string, to []string, msg []byte) error {
		calls++
		gotTo = append([]string(nil), to...)
		gotMsg = append([]byte(nil), msg...)
		return nil
	}
	msg := notification.Message{
		Title:   "任务提醒",
		Content: "内容",
		Recipients: []notification.Recipient{
			{UserID: "u1", Email: "a@example.com"},
			{UserID: "u2", Email: " "},
			{UserID: "u3", Email: "a@example.com"},
			{UserID: "u4", Email: "b@example.com"},
		},
	}
	if err := ch.Send(context.Background(), msg, validConfigMap()); err != nil {
		t.Fatalf("Send with recipients: %v", err)
	}
	if calls != 1 {
		t.Fatalf("send calls = %d, want 1", calls)
	}
	if len(gotTo) != 2 || gotTo[0] != "a@example.com" || gotTo[1] != "b@example.com" {
		t.Fatalf("recipients = %v, want audience override [a b]", gotTo)
	}
	raw := string(gotMsg)
	if !strings.Contains(raw, "To: a@example.com, b@example.com") {
		t.Fatalf("To header should use audience recipients: %s", raw)
	}
	if strings.Contains(raw, "c@example.com") {
		t.Fatalf("config default recipient should be ignored: %s", raw)
	}

	blankMsg := notification.Message{Title: "x", Recipients: []notification.Recipient{{UserID: "u1", Email: " "}}}
	before := calls
	if err := ch.Send(context.Background(), blankMsg, validConfigMap()); err == nil || !strings.Contains(err.Error(), "no recipient email addresses") {
		t.Fatalf("blank audience emails error = %v", err)
	}
	if calls != before {
		t.Fatal("sender should not be called when no audience email exists")
	}

	invalidMsg := notification.Message{Title: "x", Recipients: []notification.Recipient{{UserID: "u1", Email: "not-an-email"}}}
	if err := ch.Send(context.Background(), invalidMsg, validConfigMap()); err == nil || !strings.Contains(err.Error(), "recipient email") {
		t.Fatalf("invalid audience email error = %v", err)
	}
	if calls != before {
		t.Fatal("sender should not be called for invalid audience email")
	}
}
