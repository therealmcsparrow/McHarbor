// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package communications

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	corenotify "github.com/therealmcsparrow/mcharbor/core/notify"
	"github.com/therealmcsparrow/mcharbor/core/plugin"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

type allowAll struct{}

func (allowAll) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return true, nil
}

// recordingClient keeps the last config the host handed the plugin.
type recordingClient struct {
	mu   sync.Mutex
	last map[string]string
	sent map[string]string
}

func (c *recordingClient) Test(_ context.Context, cfg map[string]string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.last = map[string]string{}
	for k, v := range cfg {
		c.last[k] = v
	}
	return nil
}

func (c *recordingClient) Send(_ context.Context, cfg map[string]string, _ plugin.NotificationMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sent = map[string]string{}
	for k, v := range cfg {
		c.sent[k] = v
	}
	return nil
}

type recordingSource struct{ client *recordingClient }

func (s recordingSource) NotificationAdapter(string) (plugin.NotificationAdapterClient, plugin.NotificationAdapterSpec, bool) {
	return s.client, plugin.NotificationAdapterSpec{ConfigSchema: []plugin.ConfigFieldDecl{
		{Key: "host", Type: "string"},
		{Key: "password", Type: "string", Secret: true},
		{Key: "api_key", Type: "secret"},
		{Key: "subject_prefix", Type: "string"},
	}}, true
}

type channelFixture struct {
	svc    *Service
	db     *sql.DB
	vault  *coresecrets.Service
	client *recordingClient
	secret *coresecrets.Secret
	ctx    context.Context
}

func newChannelFixture(t *testing.T) *channelFixture {
	t.Helper()
	dir := t.TempDir()
	database, err := coredb.OpenSQLite(filepath.Join(dir, "communications_test.db"))
	if err != nil {
		t.Fatalf("opening test database: %v", err)
	}
	t.Cleanup(func() { closeutil.Report(database.Close(), "database") })
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatalf("migrating: %v", err)
	}
	enc, err := encryption.New(dir, "")
	if err != nil {
		t.Fatalf("encryption: %v", err)
	}
	if _, err := database.Exec("INSERT INTO users (id, username, password_hash) VALUES ('user1', 'user1', 'x')"); err != nil {
		t.Fatal(err)
	}
	client := &recordingClient{}
	svc := NewService(database, enc).WithAuthorizer(allowAll{})
	svc.SetPluginRuntime(recordingSource{client: client})
	vault := coresecrets.NewService(database, enc, allowAll{})
	sec, _, err := vault.Create(t.Context(), "user1", "", coresecrets.CreateRequest{
		Name: "SMTP_PW", Scope: coresecrets.ScopeGlobal, Value: "vault-v1",
	})
	if err != nil {
		t.Fatalf("creating secret: %v", err)
	}
	return &channelFixture{svc: svc, db: database, vault: vault, client: client, secret: sec, ctx: t.Context()}
}

func (f *channelFixture) linkedChannel(t *testing.T) *CommunicationChannel {
	t.Helper()
	ch, changes, err := f.svc.Create(f.ctx, "user1", CreateChannelInput{
		Name: "Ops mail", ChannelType: "mailer",
		Config: map[string]string{"host": "mail.invalid", "password": "${secret:SMTP_PW}"},
	})
	if err != nil {
		t.Fatalf("creating linked channel: %v", err)
	}
	if len(changes) != 1 || changes[0].Field != "password" || changes[0].LinkedSecretID != f.secret.ID {
		t.Fatalf("create changes = %+v", changes)
	}
	return ch
}

func (f *channelFixture) storedConfig(t *testing.T, id string) map[string]string {
	t.Helper()
	ch, err := f.svc.byID(f.ctx, id, true)
	if err != nil || ch == nil {
		t.Fatalf("reading channel: %v", err)
	}
	return ch.Config
}

func (f *channelFixture) linkRefs(t *testing.T, id string) int {
	t.Helper()
	var n int
	if err := f.db.QueryRow(
		"SELECT COUNT(*) FROM secret_references WHERE resource_type = 'link:communication_channels' AND resource_id = ?", id,
	).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f *channelFixture) secretVersion(t *testing.T) int {
	t.Helper()
	sec, err := f.vault.ByID(f.ctx, f.secret.ID)
	if err != nil {
		t.Fatal(err)
	}
	return sec.Version
}

func TestChannelLinkedSmtpPasswordReachesTransport(t *testing.T) {
	f := newChannelFixture(t)
	ch := f.linkedChannel(t)

	stored := f.storedConfig(t, ch.ID)
	if _, ok := stored["password"]; ok {
		t.Fatalf("a linked field must not be stored with a value: %v", stored)
	}
	if f.linkRefs(t, ch.ID) != 1 {
		t.Fatal("the link wrote no reference row")
	}

	if _, err := f.svc.TestChannel(f.ctx, ch.ID); err != nil {
		t.Fatalf("TestChannel: %v", err)
	}
	if f.client.last["password"] != "vault-v1" {
		t.Fatalf("transport got password %q, want the vault value", f.client.last["password"])
	}
	if _, ok := f.client.last[coresecrets.ConfigLinksKey]; ok {
		t.Fatal("the reserved links key reached the plugin")
	}

	if _, _, err := f.vault.Rotate(f.ctx, "user1", "", f.secret.ID, coresecrets.RotateRequest{Value: "vault-v2"}); err != nil {
		t.Fatalf("rotating: %v", err)
	}
	if _, err := f.svc.TestChannel(f.ctx, ch.ID); err != nil {
		t.Fatalf("TestChannel after rotation: %v", err)
	}
	if f.client.last["password"] != "vault-v2" {
		t.Fatalf("after rotation the transport got %q, want vault-v2", f.client.last["password"])
	}
}

func TestChannelViewShowsLinkNotValue(t *testing.T) {
	f := newChannelFixture(t)
	created := f.linkedChannel(t)
	if created.ConfigLinks["password"].SecretID != f.secret.ID {
		t.Fatalf("create response links = %+v", created.ConfigLinks)
	}

	got, err := f.svc.ByID(f.ctx, created.ID)
	if err != nil || got == nil {
		t.Fatalf("ByID: %v", err)
	}
	list, err := f.svc.List(f.ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("List: %v %d", err, len(list))
	}
	for name, ch := range map[string]*CommunicationChannel{"create": created, "detail": got, "list": &list[0]} {
		view := ch.ConfigLinks["password"]
		if view.SecretID != f.secret.ID || view.Name != "SMTP_PW" || view.Version != 1 || view.Missing {
			t.Fatalf("%s: password link = %+v", name, view)
		}
		raw, err := json.Marshal(ch)
		if err != nil {
			t.Fatal(err)
		}
		body := string(raw)
		if strings.Contains(body, "vault-v1") || strings.Contains(body, coresecrets.ConfigLinksKey) {
			t.Fatalf("%s response leaks a value or the reserved key: %s", name, body)
		}
		if !strings.Contains(body, `"configLinks"`) {
			t.Fatalf("%s response has no configLinks: %s", name, body)
		}
	}
}

func TestChannelMissingLinkErrorNamesSecretAndChannel(t *testing.T) {
	f := newChannelFixture(t)
	ch := f.linkedChannel(t)
	if _, err := f.db.Exec("DELETE FROM secrets WHERE id = ?", f.secret.ID); err != nil {
		t.Fatal(err)
	}

	_, err := f.svc.TestChannel(f.ctx, ch.ID)
	if !errors.Is(err, coresecrets.ErrLinkedSecretMissing) {
		t.Fatalf("TestChannel = %v, want ErrLinkedSecretMissing", err)
	}
	for _, want := range []string{f.secret.ID, "Ops mail", "password"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q must name %q", err, want)
		}
	}
	if code, status, ok := linkErrorStatus(err); !ok || status != http.StatusConflict || code != ErrCommChannelLinkedSecretMissing {
		t.Fatalf("mapping = %s %d %v, want the 409 linked-secret-missing code", code, status, ok)
	}

	got, err := f.svc.ByID(f.ctx, ch.ID)
	if err != nil {
		t.Fatalf("a broken link must not fail the detail view: %v", err)
	}
	if v := got.ConfigLinks["password"]; !v.Missing || v.SecretID != f.secret.ID {
		t.Fatalf("broken link view = %+v", v)
	}
}

func TestChannelSaveWithoutFieldKeepsLink(t *testing.T) {
	f := newChannelFixture(t)
	ch := f.linkedChannel(t)
	name := "Ops mail 2"
	empty := ""

	for label, in := range map[string]UpdateChannelInput{
		"name only":      {Name: &name},
		"empty password": {Config: map[string]string{"host": "mail2.invalid", "password": ""}},
		"legacy empty":   {Password: &empty},
	} {
		if _, _, err := f.svc.Update(f.ctx, "user1", ch.ID, in); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		links, err := coresecrets.ConfigLinksOf(f.storedConfig(t, ch.ID))
		if err != nil || links["password"] != f.secret.ID {
			t.Fatalf("%s: link lost: %v %v", label, links, err)
		}
		if f.linkRefs(t, ch.ID) != 1 {
			t.Fatalf("%s: reference row lost", label)
		}
	}
}

func TestChannelOwnValueOnLinkedFieldUnlinksAndLeavesSecret(t *testing.T) {
	f := newChannelFixture(t)
	ch := f.linkedChannel(t)
	before := f.secretVersion(t)

	_, changes, err := f.svc.Update(f.ctx, "user1", ch.ID, UpdateChannelInput{Config: map[string]string{"password": "typed"}})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if len(changes) != 1 || changes[0].UnlinkedSecretID != f.secret.ID || changes[0].LinkedSecretID != "" {
		t.Fatalf("changes = %+v, want one unlink", changes)
	}
	stored := f.storedConfig(t, ch.ID)
	if stored["password"] != "typed" {
		t.Fatalf("own value not stored: %v", stored)
	}
	if _, ok := stored[coresecrets.ConfigLinksKey]; ok {
		t.Fatal("the link survived an own value")
	}
	if f.linkRefs(t, ch.ID) != 0 {
		t.Fatal("the reference row survived the unlink")
	}
	if f.secretVersion(t) != before {
		t.Fatal("an own value on a linked field wrote the user secret")
	}
}

func TestChannelExplicitLinkValidatesBeforeWriting(t *testing.T) {
	f := newChannelFixture(t)
	ch := f.linkedChannel(t)
	envSecret, _, err := f.vault.Create(f.ctx, "user1", "", coresecrets.CreateRequest{
		Name: "API_KEY", Scope: coresecrets.ScopeGlobal, Value: "k",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec("UPDATE secrets SET system = 1 WHERE id = ?", envSecret.ID); err != nil {
		t.Fatal(err)
	}

	_, _, err = f.svc.Update(f.ctx, "user1", ch.ID, UpdateChannelInput{
		Config:      map[string]string{"password": "typed"},
		ConfigLinks: map[string]string{"api_key": envSecret.ID},
	})
	if !errors.Is(err, coresecrets.ErrLinkSystemSecret) {
		t.Fatalf("Update = %v, want ErrLinkSystemSecret", err)
	}
	links, err := coresecrets.ConfigLinksOf(f.storedConfig(t, ch.ID))
	if err != nil || links["password"] != f.secret.ID {
		t.Fatalf("a refused save changed the stored link: %v", links)
	}

	_, _, err = f.svc.Update(f.ctx, "user1", ch.ID, UpdateChannelInput{
		Config: map[string]string{"password": "typed"}, ConfigLinks: map[string]string{"password": f.secret.ID},
	})
	if code, status, ok := linkErrorStatus(err); !ok || status != http.StatusBadRequest || code != ErrCommChannelLinkAndValue {
		t.Fatalf("value + link = %v (%s %d)", err, code, status)
	}

	if _, _, err := f.svc.Update(f.ctx, "user1", ch.ID, UpdateChannelInput{ConfigUnlinks: []string{"password"}}); err != nil {
		t.Fatalf("unlink: %v", err)
	}
	if f.linkRefs(t, ch.ID) != 0 {
		t.Fatal("configUnlinks left the reference row")
	}
	_, changes, err := f.svc.Update(f.ctx, "user1", ch.ID, UpdateChannelInput{ConfigLinks: map[string]string{"password": f.secret.ID}})
	if err != nil || len(changes) != 1 || changes[0].LinkedSecretID != f.secret.ID {
		t.Fatalf("explicit link = %+v, %v", changes, err)
	}
}

func TestChannelUnresolvedReferenceIsRefused(t *testing.T) {
	f := newChannelFixture(t)
	_, _, err := f.svc.Create(f.ctx, "user1", CreateChannelInput{
		Name: "Ops", ChannelType: "mailer", Config: map[string]string{"password": "${secret:NOPE}"},
	})
	if !errors.Is(err, coresecrets.ErrConfigLinkUnresolved) {
		t.Fatalf("Create = %v, want ErrConfigLinkUnresolved", err)
	}
	if code, status, ok := linkErrorStatus(err); !ok || status != http.StatusBadRequest || code != ErrCommChannelLinkUnresolved {
		t.Fatalf("mapping = %s %d %v", code, status, ok)
	}
	var n int
	if err := f.db.QueryRow("SELECT COUNT(*) FROM communication_channels").Scan(&n); err != nil || n != 0 {
		t.Fatalf("a refused create left %d rows (%v)", n, err)
	}

	ch, _, err := f.svc.Create(f.ctx, "user1", CreateChannelInput{
		Name: "Ops", ChannelType: "mailer", Config: map[string]string{"subject_prefix": "${secret:NOPE}"},
	})
	if err != nil || ch.Config["subject_prefix"] != "${secret:NOPE}" {
		t.Fatalf("a non-secret field must keep its text: %v %v", ch, err)
	}
}

type denyAll struct{}

func (denyAll) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return false, nil
}

// TestChannelRenameKeepsStoredLegacyReference guards an edit that only renames a
// channel whose password still holds a pre-link ${secret:NAME}: it must succeed
// without secrets.use and must not create a link with it either.
func TestChannelRenameKeepsStoredLegacyReference(t *testing.T) {
	f := newChannelFixture(t)
	configEnc, err := f.svc.encryptConfig(map[string]string{"host": "mail.invalid", "password": "${secret:SMTP_PW}"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(
		`INSERT INTO communication_channels (id, name, channel_type, method, is_default, enabled, config_enc, created_at, updated_at)
		 VALUES ('legacy1', 'Legacy', 'mailer', '', 0, 1, ?, '2026-12-16T00:00:00Z', '2026-12-16T00:00:00Z')`, configEnc,
	); err != nil {
		t.Fatal(err)
	}

	for i, authz := range []coresecrets.Authorizer{denyAll{}, allowAll{}} {
		f.svc.WithAuthorizer(authz)
		name := "Legacy renamed " + string(rune('A'+i))
		_, changes, err := f.svc.Update(f.ctx, "user1", "legacy1", UpdateChannelInput{Name: &name})
		if err != nil {
			t.Fatalf("authorizer %T: rename failed: %v", authz, err)
		}
		if len(changes) != 0 || f.linkRefs(t, "legacy1") != 0 {
			t.Fatalf("authorizer %T: a rename created a link: %+v", authz, changes)
		}
		if got := f.storedConfig(t, "legacy1")["password"]; got != "${secret:SMTP_PW}" {
			t.Fatalf("authorizer %T: stored literal changed to %q", authz, got)
		}
	}
}

// TestChannelLinkedPasswordReachesRealSend drives a real send, the path alerts,
// workflows, password reset and plugins use, through the dispatcher as the
// module builds it: the vault value arrives and the reserved key does not.
func TestChannelLinkedPasswordReachesRealSend(t *testing.T) {
	f := newChannelFixture(t)
	ch := f.linkedChannel(t)
	dispatcher := corenotify.NewDispatcher(f.db, f.svc.enc,
		coresecrets.NewChannelLinkResolver(f.db, f.svc.enc), recordingSource{client: f.client})

	if _, err := dispatcher.SendChannel(f.ctx, corenotify.ChannelRequest{ChannelID: ch.ID, Message: "hi"}); err != nil {
		t.Fatalf("SendChannel: %v", err)
	}
	if f.client.sent["password"] != "vault-v1" {
		t.Fatalf("the send got password %q, want the vault value", f.client.sent["password"])
	}
	if _, ok := f.client.sent[coresecrets.ConfigLinksKey]; ok {
		t.Fatal("the reserved links key reached the plugin on a real send")
	}

	if _, err := f.db.Exec("DELETE FROM secrets WHERE id = ?", f.secret.ID); err != nil {
		t.Fatal(err)
	}
	f.client.sent = nil
	_, err := dispatcher.SendChannel(f.ctx, corenotify.ChannelRequest{ChannelID: ch.ID, Message: "hi"})
	if !errors.Is(err, coresecrets.ErrLinkedSecretMissing) || !strings.Contains(err.Error(), "Ops mail") {
		t.Fatalf("send with a deleted linked secret = %v, want ErrLinkedSecretMissing naming the channel", err)
	}
	if f.client.sent != nil {
		t.Fatal("a send went out with a deleted linked secret")
	}
}

// TestConfigLinksKeyMatchesNotify pins the one string core/notify duplicates
// because it may not import core/secrets.
func TestConfigLinksKeyMatchesNotify(t *testing.T) {
	if corenotify.ConfigLinksKey != coresecrets.ConfigLinksKey {
		t.Fatalf("notify key %q != secrets key %q", corenotify.ConfigLinksKey, coresecrets.ConfigLinksKey)
	}
}

func TestChannelDeleteRemovesLinkReferences(t *testing.T) {
	f := newChannelFixture(t)
	ch := f.linkedChannel(t)
	if err := f.vault.Delete(f.ctx, f.secret.ID, true); !errors.Is(err, coresecrets.ErrLinkedInUse) {
		t.Fatalf("deleting a linked secret = %v, want ErrLinkedInUse", err)
	}

	deleted, err := f.svc.Delete(f.ctx, ch.ID)
	if err != nil || !deleted {
		t.Fatalf("Delete = %v, %v", deleted, err)
	}
	if f.linkRefs(t, ch.ID) != 0 {
		t.Fatal("the channel's link references survived its delete")
	}
	if err := f.vault.Delete(f.ctx, f.secret.ID, false); err != nil {
		t.Fatalf("the secret is still blocked after its channel went: %v", err)
	}
}
