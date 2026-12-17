package notification_test

import (
	"context"
	"errors"
	"testing"

	"github.com/dezhishen/now-and-again/backend/pkg/notification"
)

type fakeChannel struct {
	name     string
	display  string
	schema   []notification.ConfigField
	validate func(map[string]any) error
	send     func(context.Context, notification.Message, map[string]any) error
}

func (f *fakeChannel) Name() string                             { return f.name }
func (f *fakeChannel) DisplayName() string                      { return f.display }
func (f *fakeChannel) Description() string                      { return "fake channel" }
func (f *fakeChannel) ConfigSchema() []notification.ConfigField { return f.schema }
func (f *fakeChannel) ValidateConfig(cfg map[string]any) error {
	if f.validate != nil {
		return f.validate(cfg)
	}
	return nil
}
func (f *fakeChannel) Send(ctx context.Context, msg notification.Message, cfg map[string]any) error {
	if f.send != nil {
		return f.send(ctx, msg, cfg)
	}
	return nil
}

func TestRegistry_RegisterGetAndSortedDescriptors(t *testing.T) {
	reg := notification.NewRegistry()
	b := &fakeChannel{
		name:    "zeta",
		display: "Zeta",
		schema:  []notification.ConfigField{{Key: "token", Label: "Token", Type: "password", Required: true}},
	}
	a := &fakeChannel{name: "alpha", display: "Alpha"}
	reg.Register(b)
	reg.Register(a)

	if reg.Get("zeta") != b || reg.Get("alpha") != a || reg.Get("missing") != nil {
		t.Fatal("Get/registry lookup failed")
	}
	all := reg.All()
	if len(all) != 2 || all[0].Name() != "alpha" || all[1].Name() != "zeta" {
		t.Fatalf("All order = %v", []string{all[0].Name(), all[1].Name()})
	}
	descriptors := reg.Descriptors()
	if len(descriptors) != 2 || descriptors[0].Name != "alpha" || descriptors[1].Name != "zeta" {
		t.Fatalf("descriptors = %+v", descriptors)
	}
	if descriptors[1].DisplayName != "Zeta" || len(descriptors[1].ConfigSchema) != 1 || descriptors[1].ConfigSchema[0].Key != "token" {
		t.Fatalf("descriptor schema not preserved: %+v", descriptors[1])
	}
}

func TestRegistry_RejectsInvalidRegistration(t *testing.T) {
	cases := []struct {
		name string
		ch   notification.Channel
	}{
		{"nil", nil},
		{"empty name", &fakeChannel{name: ""}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("expected panic")
				}
			}()
			notification.NewRegistry().Register(tc.ch)
		})
	}

	reg := notification.NewRegistry()
	reg.Register(&fakeChannel{name: "dup"})
	defer func() {
		if recover() == nil {
			t.Fatal("duplicate registration should panic")
		}
	}()
	reg.Register(&fakeChannel{name: "dup"})
}

func TestChannelInterfaceBehavior(t *testing.T) {
	expected := errors.New("send failed")
	ch := &fakeChannel{
		name: "fake",
		validate: func(cfg map[string]any) error {
			if cfg["token"] != "ok" {
				return errors.New("bad token")
			}
			return nil
		},
		send: func(_ context.Context, msg notification.Message, _ map[string]any) error {
			if msg.Title == "fail" {
				return expected
			}
			return nil
		},
	}
	if err := ch.ValidateConfig(map[string]any{"token": "no"}); err == nil {
		t.Fatal("expected validation error")
	}
	if err := ch.ValidateConfig(map[string]any{"token": "ok"}); err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}
	if err := ch.Send(context.Background(), notification.Message{Title: "fail"}, nil); !errors.Is(err, expected) {
		t.Fatalf("Send error = %v, want %v", err, expected)
	}
}
