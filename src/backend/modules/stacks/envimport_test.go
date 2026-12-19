// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

const importSecretValue = "s3cr3t-import-value-7731"

func loadVars(ctx context.Context, t *testing.T, svc *Service) map[string]string {
	t.Helper()
	vars, err := svc.loadEnvVars(ctx, "s1")
	if err != nil {
		t.Fatal(err)
	}
	return vars
}

func revealSecret(ctx context.Context, t *testing.T, svc *Service, id string) string {
	t.Helper()
	val, err := svc.vault.(*secrets.Service).Reveal(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return val
}

func newImportService(t *testing.T) (*Service, string) {
	t.Helper()
	svc := newListTestService(t)
	seedStack(t, svc, "s1", "web", false)
	if _, err := svc.db.Exec("INSERT INTO users (id, username, password_hash) VALUES ('u1', 'u1', 'x')"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if _, err := svc.db.Exec("UPDATE stacks SET project_path = ? WHERE id = 's1'", dir); err != nil {
		t.Fatal(err)
	}
	// The save records each reference the import checked, which asks the vault for secrets.use too.
	svc.SetPermissionChecker(allowAll{})
	return svc, dir
}

func importAllowed() EnvImportAuth {
	return EnvImportAuth{Vault: true, Use: func(context.Context, string) (bool, error) { return true, nil }}
}

func listVault(ctx context.Context, t *testing.T, svc *Service) []secrets.Secret {
	t.Helper()
	list, _, err := svc.vault.List(ctx, secrets.ListFilter{IncludeSystem: true}, 1, 1000)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func vaultNames(ctx context.Context, t *testing.T, svc *Service) []string {
	t.Helper()
	var names []string
	for _, s := range listVault(ctx, t, svc) {
		names = append(names, s.Name)
	}
	return names
}

func readEnvFile(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestPreviewEnvImportNeverReturnsSecretLookingValues(t *testing.T) {
	svc, _ := newImportService(t)
	ctx := signedInCtx("u1")
	if err := svc.saveEnvVars(ctx, "s1", map[string]string{"KEEP": "k", "SAME": "x", "OLD": "o"}); err != nil {
		t.Fatal(err)
	}
	text := "DB_PASSWORD=" + importSecretValue + "\nPLAIN=hello\nSAME=x\nKEEP=changed\nAPI_TOKEN=\"" + importSecretValue + "\"\n"
	pv, err := svc.PreviewEnvImport(ctx, "web", EnvImportRequest{Text: text}, importAllowed())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(pv)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), importSecretValue) {
		t.Fatalf("preview leaked a secret-looking value: %s", raw)
	}
	byKey := map[string]EnvImportRow{}
	for _, r := range pv.Rows {
		byKey[r.Key] = r
	}
	if r := byKey["DB_PASSWORD"]; !r.Masked || r.Value != EnvMaskSentinel || r.Status != EnvStatusNew || r.SuggestedName != "WEB_DB_PASSWORD" {
		t.Fatalf("DB_PASSWORD row = %+v", r)
	}
	if r := byKey["PLAIN"]; r.Masked || r.Value != "hello" {
		t.Fatalf("PLAIN row = %+v", r)
	}
	if byKey["SAME"].Status != EnvStatusUnchanged || byKey["KEEP"].Status != EnvStatusChanged {
		t.Fatalf("statuses = %+v", byKey)
	}
	if len(pv.Removed) != 1 || pv.Removed[0] != "OLD" {
		t.Fatalf("removed = %v", pv.Removed)
	}
}

func TestImportEnvMergeKeepsAndReplaceDrops(t *testing.T) {
	for _, mode := range []string{EnvImportModeMerge, EnvImportModeReplace} {
		t.Run(mode, func(t *testing.T) {
			svc, dir := newImportService(t)
			ctx := signedInCtx("u1")
			if err := svc.saveEnvVars(ctx, "s1", map[string]string{"OLD": "o", "SAME": "x", "KEEP": "k"}); err != nil {
				t.Fatal(err)
			}
			res, err := svc.ImportEnv(ctx, "u1", "web", EnvImportRequest{Text: "NEW=1\nSAME=x\nKEEP=z", Mode: mode}, importAllowed())
			if err != nil {
				t.Fatal(err)
			}
			got := loadVars(ctx, t, svc)
			file := readEnvFile(t, dir)
			if res.Added != 1 || res.Unchanged != 1 || res.Changed != 1 {
				t.Fatalf("counts = %+v", res)
			}
			_, hasOld := got["OLD"]
			if mode == EnvImportModeMerge {
				if !hasOld || res.Removed != 0 || !strings.Contains(file, "OLD=o") {
					t.Fatalf("merge must keep OLD: %v removed=%d file=%q", got, res.Removed, file)
				}
			} else if hasOld || res.Removed != 1 || strings.Contains(file, "OLD") {
				t.Fatalf("replace must drop OLD: %v removed=%d file=%q", got, res.Removed, file)
			}
			if got["KEEP"] != "z" || got["NEW"] != "1" {
				t.Fatalf("vars = %v", got)
			}
		})
	}
}

func TestImportEnvVaultRowsCreateSecretsAndStoreReferences(t *testing.T) {
	svc, dir := newImportService(t)
	ctx := signedInCtx("u1")
	text := "DB_PASSWORD=" + importSecretValue + "\nPLAIN=hello"
	res, err := svc.ImportEnv(ctx, "u1", "web", EnvImportRequest{
		Text:  text,
		Vault: []EnvImportVaultRow{{Key: "DB_PASSWORD", Name: "WEB_DB_PASSWORD"}},
	}, importAllowed())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Vaulted) != 1 || res.Vaulted[0] != "WEB_DB_PASSWORD" || res.VaultScope != EnvVaultScopeStack {
		t.Fatalf("result = %+v", res)
	}
	got := loadVars(ctx, t, svc)
	if got["DB_PASSWORD"] != "${secret:WEB_DB_PASSWORD}" || got["PLAIN"] != "hello" {
		t.Fatalf("stack vars = %v", got)
	}
	if file := readEnvFile(t, dir); strings.Contains(file, importSecretValue) {
		t.Fatalf(".env holds the vaulted value: %q", file)
	}
	list := listVault(ctx, t, svc)
	if len(list) != 1 || list[0].Scope != secrets.ScopeStack || list[0].StackName == nil || *list[0].StackName != "web" || list[0].Kind != secrets.KindEnv {
		t.Fatalf("secret = %+v", list)
	}
	if val := revealSecret(ctx, t, svc, list[0].ID); val != importSecretValue {
		t.Fatalf("vault value = %q", val)
	}
}

func TestImportEnvEnvironmentScope(t *testing.T) {
	svc, _ := newImportService(t)
	ctx := signedInCtx("u1")
	_, err := svc.ImportEnv(ctx, "u1", "web", EnvImportRequest{
		Text: "API_TOKEN=abc123", VaultScope: EnvVaultScopeEnvironment,
		Vault: []EnvImportVaultRow{{Key: "API_TOKEN", Name: "WEB_API_TOKEN"}},
	}, importAllowed())
	if err != nil {
		t.Fatal(err)
	}
	list := listVault(ctx, t, svc)
	if len(list) != 1 || list[0].Scope != secrets.ScopeEnvironment || list[0].StackName != nil {
		t.Fatalf("secret = %+v", list)
	}
}

func TestImportEnvExistingVaultNameIsNeverOverwritten(t *testing.T) {
	svc, _ := newImportService(t)
	ctx := signedInCtx("u1")
	envID := "envAAA"
	orig, _, err := svc.vault.Create(ctx, "u1", envID, secrets.CreateRequest{Name: "WEB_DB_PASSWORD", Scope: secrets.ScopeEnvironment, EnvironmentID: &envID, Value: "original"})
	if err != nil {
		t.Fatal(err)
	}
	req := EnvImportRequest{Text: "DB_PASSWORD=" + importSecretValue, Vault: []EnvImportVaultRow{{Key: "DB_PASSWORD", Name: "WEB_DB_PASSWORD"}}}

	if _, err := svc.ImportEnv(ctx, "u1", "web", req, importAllowed()); !errors.Is(err, ErrEnvImportVaultExists) {
		t.Fatalf("err = %v, want ErrEnvImportVaultExists", err)
	}
	if got := loadVars(ctx, t, svc); len(got) != 0 {
		t.Fatalf("stack changed on a refused import: %v", got)
	}
	pv, err := svc.PreviewEnvImport(ctx, "web", EnvImportRequest{Text: req.Text}, importAllowed())
	if err != nil {
		t.Fatal(err)
	}
	if !pv.Rows[0].VaultExists || !pv.Rows[0].VaultExistsLinkable {
		t.Fatalf("preview must flag the existing secret: %+v", pv.Rows[0])
	}

	// The imported value differs from the secret's, so a plain link is refused: linking would
	// swap the value without anyone saying so.
	req.Vault[0].Link = true
	if _, err := svc.ImportEnv(ctx, "u1", "web", req, importAllowed()); !errors.Is(err, ErrEnvImportVaultDiffers) {
		t.Fatalf("err = %v, want ErrEnvImportVaultDiffers", err)
	}
	req.Vault[0].AcceptDifferent = true
	res, err := svc.ImportEnv(ctx, "u1", "web", req, importAllowed())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Linked) != 1 || len(res.Vaulted) != 0 {
		t.Fatalf("result = %+v", res)
	}
	if got := loadVars(ctx, t, svc); got["DB_PASSWORD"] != "${secret:WEB_DB_PASSWORD}" {
		t.Fatalf("vars = %v", got)
	}
	if val := revealSecret(ctx, t, svc, orig.ID); val != "original" {
		t.Fatalf("existing secret was overwritten: %q", val)
	}
}

func TestImportEnvLinkNeedsSecretsUse(t *testing.T) {
	svc, _ := newImportService(t)
	ctx := signedInCtx("u1")
	envID := "envAAA"
	if _, _, err := svc.vault.Create(ctx, "u1", envID, secrets.CreateRequest{Name: "WEB_DB_PASSWORD", Scope: secrets.ScopeEnvironment, EnvironmentID: &envID, Value: "original"}); err != nil {
		t.Fatal(err)
	}
	denied := EnvImportAuth{Vault: true, Use: func(context.Context, string) (bool, error) { return false, nil }}
	req := EnvImportRequest{Text: "DB_PASSWORD=x", Vault: []EnvImportVaultRow{{Key: "DB_PASSWORD", Name: "WEB_DB_PASSWORD", Link: true}}}
	if _, err := svc.ImportEnv(ctx, "u1", "web", req, denied); !errors.Is(err, ErrEnvImportVaultDenied) {
		t.Fatalf("err = %v, want ErrEnvImportVaultDenied", err)
	}
}

func TestImportEnvVaultRowsNeedPermission(t *testing.T) {
	svc, _ := newImportService(t)
	ctx := signedInCtx("u1")
	req := EnvImportRequest{Text: "DB_PASSWORD=x", Vault: []EnvImportVaultRow{{Key: "DB_PASSWORD", Name: "WEB_DB_PASSWORD"}}}
	if _, err := svc.ImportEnv(ctx, "u1", "web", req, EnvImportAuth{}); !errors.Is(err, ErrEnvImportVaultDenied) {
		t.Fatalf("err = %v, want ErrEnvImportVaultDenied", err)
	}
	if n := vaultNames(ctx, t, svc); len(n) != 0 {
		t.Fatalf("secrets created without permission: %v", n)
	}
	// Plain rows never need the vault permissions.
	if _, err := svc.ImportEnv(ctx, "u1", "web", EnvImportRequest{Text: "A=1"}, EnvImportAuth{}); err != nil {
		t.Fatalf("plain import: %v", err)
	}
}

func TestImportEnvRollsBackCreatedSecretsWhenTheStackSaveFails(t *testing.T) {
	req := EnvImportRequest{Text: "DB_PASSWORD=x\nAPI_TOKEN=y", Vault: []EnvImportVaultRow{
		{Key: "DB_PASSWORD", Name: "WEB_DB_PASSWORD"}, {Key: "API_TOKEN", Name: "WEB_API_TOKEN"},
	}}

	t.Run("database save fails", func(t *testing.T) {
		svc, dir := newImportService(t)
		ctx := signedInCtx("u1")
		// A trigger makes only the insert fail, so the secrets are created before the save is reached.
		if _, err := svc.db.Exec("CREATE TRIGGER refuse_env_insert BEFORE INSERT ON stack_environment_variables BEGIN SELECT RAISE(ABORT, 'refused'); END"); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.ImportEnv(ctx, "u1", "web", req, importAllowed()); err == nil {
			t.Fatal("expected the import to fail")
		}
		if n := vaultNames(ctx, t, svc); len(n) != 0 {
			t.Fatalf("secrets left behind: %v", n)
		}
		if file := readEnvFile(t, dir); strings.Contains(file, "secret:") {
			t.Fatalf(".env kept the failed import: %q", file)
		}
	})
	t.Run("file write fails", func(t *testing.T) {
		svc, _ := newImportService(t)
		ctx := signedInCtx("u1")
		if _, err := svc.db.Exec("UPDATE stacks SET project_path = ? WHERE id = 's1'", filepath.Join(t.TempDir(), "missing", "dir")); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.ImportEnv(ctx, "u1", "web", req, importAllowed()); err == nil {
			t.Fatal("expected the import to fail")
		}
		if n := vaultNames(ctx, t, svc); len(n) != 0 {
			t.Fatalf("secrets left behind: %v", n)
		}
	})
}

func TestImportEnvRefusesInvalidText(t *testing.T) {
	svc, _ := newImportService(t)
	ctx := signedInCtx("u1")
	_, err := svc.ImportEnv(ctx, "u1", "web", EnvImportRequest{Text: "A=1\n1BAD=2"}, importAllowed())
	if !errors.Is(err, ErrEnvImportInvalid) || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("err = %v", err)
	}
	if got := loadVars(ctx, t, svc); len(got) != 0 {
		t.Fatalf("a refused import stored %v", got)
	}
}

func TestImportEnvMaskSentinelKeepsTheStoredValue(t *testing.T) {
	svc, dir := newImportService(t)
	ctx := signedInCtx("u1")
	if err := svc.saveEnvVars(ctx, "s1", map[string]string{"DB_PASSWORD": "real-password-5521"}); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{EnvImportModeMerge, EnvImportModeReplace} {
		res, err := svc.ImportEnv(ctx, "u1", "web", EnvImportRequest{Text: "DB_PASSWORD=" + EnvMaskSentinel + "\nNEW=1", Mode: mode}, importAllowed())
		if err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		if got := loadVars(ctx, t, svc); got["DB_PASSWORD"] != "real-password-5521" || got["NEW"] != "1" {
			t.Fatalf("%s: the mask replaced the credential: %v", mode, got)
		}
		if res.Changed != 0 || res.Unchanged < 1 {
			t.Fatalf("%s: counts = %+v, want the masked row unchanged", mode, res)
		}
		if file := readEnvFile(t, dir); strings.Contains(file, EnvMaskSentinel) || !strings.Contains(file, "real-password-5521") {
			t.Fatalf("%s: .env = %q", mode, file)
		}
	}
}

func TestImportEnvMaskSentinelWithNothingToKeepIsRefusedWithItsLine(t *testing.T) {
	svc, _ := newImportService(t)
	ctx := signedInCtx("u1")
	text := "A=1\nDB_PASSWORD=" + EnvMaskSentinel

	_, err := svc.ImportEnv(ctx, "u1", "web", EnvImportRequest{Text: text}, importAllowed())
	if !errors.Is(err, ErrEnvImportInvalid) || !strings.Contains(err.Error(), "line 2: masked_value") {
		t.Fatalf("err = %v, want a refusal naming line 2", err)
	}
	if got := loadVars(ctx, t, svc); len(got) != 0 {
		t.Fatalf("a refused import stored %v", got)
	}
	pv, err := svc.PreviewEnvImport(ctx, "web", EnvImportRequest{Text: text}, importAllowed())
	if err != nil || len(pv.Errors) != 1 || pv.Errors[0].Line != 2 || pv.Errors[0].Code != "masked_value" {
		t.Fatalf("preview errors = %+v err=%v", pv, err)
	}
}

func TestImportEnvMaskSentinelOnAVaultRowIsRefused(t *testing.T) {
	svc, _ := newImportService(t)
	ctx := signedInCtx("u1")
	if err := svc.saveEnvVars(ctx, "s1", map[string]string{"DB_PASSWORD": "real-password-5521"}); err != nil {
		t.Fatal(err)
	}
	req := EnvImportRequest{Text: "DB_PASSWORD=" + EnvMaskSentinel, Vault: []EnvImportVaultRow{{Key: "DB_PASSWORD", Name: "WEB_DB_PASSWORD"}}}
	if _, err := svc.ImportEnv(ctx, "u1", "web", req, importAllowed()); !errors.Is(err, ErrEnvImportInvalid) {
		t.Fatalf("err = %v, want ErrEnvImportInvalid", err)
	}
	if n := vaultNames(ctx, t, svc); len(n) != 0 {
		t.Fatalf("the bullets were vaulted: %v", n)
	}
	if got := loadVars(ctx, t, svc); got["DB_PASSWORD"] != "real-password-5521" {
		t.Fatalf("stored value changed: %v", got)
	}
}

func TestImportEnvReferenceNeedsSecretsUseAtTheSecretsScope(t *testing.T) {
	svc, _ := newImportService(t)
	ctx := signedInCtx("u1")
	envID := "envAAA"
	if _, _, err := svc.vault.Create(ctx, "u1", envID, secrets.CreateRequest{Name: "TEAM_DB_PASSWORD", Scope: secrets.ScopeEnvironment, EnvironmentID: &envID, Value: "v"}); err != nil {
		t.Fatal(err)
	}
	req := EnvImportRequest{Text: "DB_PASSWORD=${secret:TEAM_DB_PASSWORD}\nURL=postgres://u:${secret:TEAM_DB_PASSWORD}@db/x"}
	deniedAuth := EnvImportAuth{Use: func(context.Context, string) (bool, error) { return false, nil }}

	if _, err := svc.ImportEnv(ctx, "u1", "web", req, deniedAuth); !errors.Is(err, ErrEnvImportSecretRef) || !strings.Contains(err.Error(), "line 1: secret_reference_denied") {
		t.Fatalf("err = %v, want ErrEnvImportSecretRef naming line 1", err)
	}
	if got := loadVars(ctx, t, svc); len(got) != 0 {
		t.Fatalf("a refused import stored %v", got)
	}
	pv, err := svc.PreviewEnvImport(ctx, "web", req, deniedAuth)
	if err != nil || len(pv.Errors) != 2 || pv.Errors[0].Code != "secret_reference_denied" {
		t.Fatalf("preview errors = %+v err=%v", pv, err)
	}

	var asked []string
	allowed := EnvImportAuth{Use: func(_ context.Context, env string) (bool, error) { asked = append(asked, env); return true, nil }}
	if _, err := svc.ImportEnv(ctx, "u1", "web", req, allowed); err != nil {
		t.Fatalf("with secrets.use: %v", err)
	}
	if len(asked) != 1 || asked[0] != envID {
		t.Fatalf("secrets.use was asked at %v, want once at the secret's environment %s", asked, envID)
	}
	if got := loadVars(ctx, t, svc); got["DB_PASSWORD"] != "${secret:TEAM_DB_PASSWORD}" {
		t.Fatalf("vars = %v", got)
	}

	unknown := EnvImportRequest{Text: "X=${secret:NOT_THERE}"}
	if _, err := svc.ImportEnv(ctx, "u1", "web", unknown, allowed); !errors.Is(err, ErrEnvImportSecretRef) {
		t.Fatalf("a reference nobody can verify: err = %v, want ErrEnvImportSecretRef", err)
	}
}

// noDeleteVault is a vault whose Delete always fails, to leave an orphan behind.
type noDeleteVault struct{ SecretVault }

func (noDeleteVault) Delete(context.Context, string, bool) error { return errors.New("vault is down") }

func TestImportEnvNamesTheSecretsItCouldNotRollBack(t *testing.T) {
	svc, _ := newImportService(t)
	ctx := signedInCtx("u1")
	svc.SetSecretVault(noDeleteVault{svc.vault})
	if _, err := svc.db.Exec("CREATE TRIGGER refuse_env_insert BEFORE INSERT ON stack_environment_variables BEGIN SELECT RAISE(ABORT, 'refused'); END"); err != nil {
		t.Fatal(err)
	}
	req := EnvImportRequest{Text: "DB_PASSWORD=x", Vault: []EnvImportVaultRow{{Key: "DB_PASSWORD", Name: "WEB_DB_PASSWORD"}}}
	_, err := svc.ImportEnv(ctx, "u1", "web", req, importAllowed())
	if err == nil || !strings.Contains(err.Error(), "remove them by hand: WEB_DB_PASSWORD") {
		t.Fatalf("err = %v, want the orphaned secret named", err)
	}
}

func TestImportEnvCapsTheLinesItNames(t *testing.T) {
	svc, _ := newImportService(t)
	_, err := svc.ImportEnv(context.Background(), "u1", "web", EnvImportRequest{Text: strings.Repeat("1bad=x\n", 250)}, importAllowed())
	if err == nil || !strings.Contains(err.Error(), "and 150 more") || strings.Count(err.Error(), "invalid_name") != EnvImportMaxDiagnostics {
		t.Fatalf("err = %v", err)
	}
}

func TestEnvVaultName(t *testing.T) {
	cases := map[[2]string]string{
		{"web", "DB_PASSWORD"}:           "WEB_DB_PASSWORD",
		{"my-stack", "api.key"}:          "MY_STACK_API_KEY",
		{"1app", "x"}:                    "V_1APP_X",
		{"web", strings.Repeat("A", 80)}: "WEB_" + strings.Repeat("A", 60),
	}
	for in, want := range cases {
		if got := EnvVaultName(in[0], in[1]); got != want {
			t.Errorf("EnvVaultName(%q,%q) = %q, want %q", in[0], in[1], got, want)
		}
		if err := secrets.ValidateName(EnvVaultName(in[0], in[1])); err != nil {
			t.Errorf("EnvVaultName(%q,%q) is not a valid vault name", in[0], in[1])
		}
	}
}
