// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package notify

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// sendRecorder is a notification adapter that keeps every config it was sent.
type sendRecorder struct{ sent []map[string]string }

func (r *sendRecorder) Test(context.Context, map[string]string) error { return nil }

func (r *sendRecorder) Send(_ context.Context, cfg map[string]string, _ plugin.NotificationMessage) error {
	cp := map[string]string{}
	for k, v := range cfg {
		cp[k] = v
	}
	r.sent = append(r.sent, cp)
	return nil
}

type recorderSource struct{ client *sendRecorder }

func (s recorderSource) NotificationAdapter(string) (plugin.NotificationAdapterClient, plugin.NotificationAdapterSpec, bool) {
	return s.client, plugin.NotificationAdapterSpec{}, true
}

// stubResolver fills password from a fixed value, the way the vault adapter does.
type stubResolver struct {
	value string
	err   error
	calls int
	seen  []string
}

func (s *stubResolver) ResolveConfigLinks(_ context.Context, channelID, channelName string, cfg map[string]string) (map[string]string, error) {
	s.calls++
	s.seen = append(s.seen, channelID, channelName)
	if s.err != nil {
		return nil, s.err
	}
	out := map[string]string{}
	for k, v := range cfg {
		if k != ConfigLinksKey {
			out[k] = v
		}
	}
	out["password"] = s.value
	return out, nil
}

func linkedChannelDispatcher(t *testing.T, links ConfigLinkResolver) (*Dispatcher, *sendRecorder) {
	t.Helper()
	db, enc := openDispatcherTestDB(t)
	insertCommunicationChannelWithConfig(t, db, enc, "mail-1", "Ops mail", "mailer", true, true, map[string]string{
		"host":         "mail.invalid",
		ConfigLinksKey: `{"password":"secret-1"}`,
	})
	rec := &sendRecorder{}
	return NewDispatcher(db, enc, links, recorderSource{client: rec}), rec
}

func send(d *Dispatcher) error {
	_, err := d.SendChannel(context.Background(), ChannelRequest{ChannelID: "mail-1", Message: "hello"})
	return err
}

func TestSendThroughLinkedChannelResolvesAndStripsKey(t *testing.T) {
	resolver := &stubResolver{value: "vault-value"}
	d, rec := linkedChannelDispatcher(t, resolver)
	if err := send(d); err != nil {
		t.Fatalf("SendChannel: %v", err)
	}
	if len(rec.sent) != 1 {
		t.Fatalf("plugin sends = %d, want 1", len(rec.sent))
	}
	if rec.sent[0]["password"] != "vault-value" || rec.sent[0]["host"] != "mail.invalid" {
		t.Fatalf("plugin got %v", rec.sent[0])
	}
	if _, ok := rec.sent[0][ConfigLinksKey]; ok {
		t.Fatal("the reserved links key reached the plugin")
	}
	if strings.Join(resolver.seen, ",") != "mail-1,Ops mail" {
		t.Fatalf("resolver was asked about %v, want the channel id and name", resolver.seen)
	}
}

func TestSendThroughLinkedChannelWithoutResolverIsRefused(t *testing.T) {
	d, rec := linkedChannelDispatcher(t, nil)
	err := send(d)
	if !errors.Is(err, ErrConfigLinksUnresolvable) {
		t.Fatalf("SendChannel = %v, want ErrConfigLinksUnresolvable", err)
	}
	if !strings.Contains(err.Error(), "Ops mail") {
		t.Fatalf("refusal %q must name the channel", err)
	}
	if len(rec.sent) != 0 {
		t.Fatal("a linked channel was sent to without resolving its links")
	}
}

func TestSendThroughLinkedChannelFailsOnResolverError(t *testing.T) {
	missing := errors.New("linked secret is missing")
	d, rec := linkedChannelDispatcher(t, &stubResolver{err: missing})
	if err := send(d); !errors.Is(err, missing) {
		t.Fatalf("SendChannel = %v, want the resolver's error", err)
	}
	if len(rec.sent) != 0 {
		t.Fatal("the send went out although resolving its links failed")
	}
}

func TestSendWithoutLinksIsUnchanged(t *testing.T) {
	db, enc := openDispatcherTestDB(t)
	insertCommunicationChannelWithConfig(t, db, enc, "mail-1", "Ops mail", "mailer", true, true,
		map[string]string{"host": "mail.invalid", "password": "own"})
	for _, resolver := range []*stubResolver{nil, {value: "never"}} {
		rec := &sendRecorder{}
		var links ConfigLinkResolver
		if resolver != nil {
			links = resolver
		}
		d := NewDispatcher(db, enc, links, recorderSource{client: rec})
		if err := send(d); err != nil {
			t.Fatalf("SendChannel: %v", err)
		}
		if len(rec.sent) != 1 || rec.sent[0]["password"] != "own" {
			t.Fatalf("plugin got %v, want the own value", rec.sent)
		}
		if resolver != nil && resolver.calls != 0 {
			t.Fatal("the resolver was called for a config with no links")
		}
	}
}
