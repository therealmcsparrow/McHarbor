// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

const (
	testTokenA = "agt_0123456789abcdef0123456789abcdef"
	testTokenB = "agt_fedcba9876543210fedcba9876543210"
)

// fakeTokenHost is a tokenHost over an in-memory environment and file table. Paths not in files
// fall through to the real filesystem (the seal lives in a t.TempDir), except the well-known
// secret path, which is absent unless the test puts it there.
func fakeTokenHost(env, files map[string]string) tokenHost {
	return tokenHost{
		getenv: func(k string) string { return env[k] },
		readFile: func(p string) ([]byte, error) {
			if v, ok := files[p]; ok {
				return []byte(v), nil
			}
			if p == agentTokenSecretPath {
				return nil, fs.ErrNotExist
			}
			return readBoundedFile(p)
		},
		machineID:   func() string { return "0123456789abcdef0123456789abcdef" },
		checkPerms:  runtime.GOOS != "windows",
		canSeal:     true,
		installKind: InstallKindNative,
	}
}

// fakeCreds stands in for systemd-creds: "encrypt" prefixes and base64s, "decrypt" reverses it.
func fakeCreds(calls *[]string) func(context.Context, []byte, ...string) ([]byte, error) {
	return func(_ context.Context, in []byte, args ...string) ([]byte, error) {
		*calls = append(*calls, strings.Join(args, " "))
		switch args[0] {
		case "encrypt":
			return []byte(base64.StdEncoding.EncodeToString(append([]byte("CRED:"), in...))), nil
		case "decrypt":
			raw, err := base64.StdEncoding.DecodeString(string(in))
			if err != nil || !bytes.HasPrefix(raw, []byte("CRED:")) {
				return nil, errors.New("bad credential")
			}
			return raw[len("CRED:"):], nil
		}
		return nil, errors.New("unexpected verb")
	}
}

func mustSeal(t *testing.T, h tokenHost, dir, tok string) string {
	t.Helper()
	scheme, err := sealAgentToken(context.Background(), h, dir, tok)
	if err != nil {
		t.Fatalf("sealAgentToken: %v", err)
	}
	return scheme
}

func TestResolveAgentTokenSourceOrder(t *testing.T) {
	credDir := "creds"
	credPath := filepath.Join(credDir, agentTokenCredentialName)
	cases := []struct {
		name       string
		env        map[string]string
		files      map[string]string
		seal       string
		wantSource string
		wantToken  string
		wantErr    string
	}{
		{
			name:       "token file beats every other source",
			env:        map[string]string{agentTokenFileEnv: "/etc/tok", "CREDENTIALS_DIRECTORY": credDir, agentTokenEnv: testTokenB},
			files:      map[string]string{"/etc/tok": testTokenA + "\n", agentTokenSecretPath: testTokenB, credPath: testTokenB},
			seal:       testTokenB,
			wantSource: tokenSourceFile, wantToken: testTokenA,
		},
		{
			name:       "secret file beats credential, seal and env",
			env:        map[string]string{"CREDENTIALS_DIRECTORY": credDir, agentTokenEnv: testTokenB},
			files:      map[string]string{agentTokenSecretPath: testTokenA, credPath: testTokenB},
			seal:       testTokenB,
			wantSource: tokenSourceSecret, wantToken: testTokenA,
		},
		{
			name:       "systemd credential beats seal and env",
			env:        map[string]string{"CREDENTIALS_DIRECTORY": credDir, agentTokenEnv: testTokenB},
			files:      map[string]string{credPath: testTokenA},
			seal:       testTokenB,
			wantSource: tokenSourceCredential, wantToken: testTokenA,
		},
		{
			name:       "seal beats an equal env token",
			env:        map[string]string{agentTokenEnv: testTokenA},
			seal:       testTokenA,
			wantSource: tokenSourceSealed, wantToken: testTokenA,
		},
		{
			name:       "a different env token replaces the seal",
			env:        map[string]string{agentTokenEnv: testTokenB},
			seal:       testTokenA,
			wantSource: tokenSourceEnv, wantToken: testTokenB,
		},
		{
			name:       "seal alone",
			seal:       testTokenA,
			wantSource: tokenSourceSealed, wantToken: testTokenA,
		},
		{
			name:       "env alone",
			env:        map[string]string{agentTokenEnv: testTokenA},
			wantSource: tokenSourceEnv, wantToken: testTokenA,
		},
		{
			name:    "nothing at all",
			wantErr: "no agent token",
		},
		{
			name:    "a named token file that is missing does not fall through",
			env:     map[string]string{agentTokenFileEnv: filepath.Join("missing", "tok"), agentTokenEnv: testTokenA},
			wantErr: "MCHARBOR_AGENT_TOKEN_FILE",
		},
		{
			name:    "an empty secret file does not fall through",
			env:     map[string]string{agentTokenEnv: testTokenA},
			files:   map[string]string{agentTokenSecretPath: "\n"},
			wantErr: "empty",
		},
		{
			name:    "an env token with whitespace inside is refused",
			env:     map[string]string{agentTokenEnv: "agt_ab cd"},
			wantErr: "whitespace",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			h := fakeTokenHost(tc.env, tc.files)
			if tc.seal != "" {
				mustSeal(t, h, dir, tc.seal)
			}
			res, err := resolveAgentToken(context.Background(), h, dir)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %v, want one containing %q", err, tc.wantErr)
				}
				if err != nil && strings.Contains(err.Error(), testTokenA) {
					t.Fatalf("the error leaks the token: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveAgentToken: %v", err)
			}
			if res.Source != tc.wantSource || res.Token != tc.wantToken {
				t.Fatalf("got %s/%s, want %s/%s", res.Source, res.Token, tc.wantSource, tc.wantToken)
			}
			if res.NeedsSeal() != (tc.wantSource == tokenSourceEnv) {
				t.Fatalf("NeedsSeal = %v for source %s", res.NeedsSeal(), res.Source)
			}
		})
	}
}

func TestResolveAgentTokenBrokenSeal(t *testing.T) {
	dir := t.TempDir()
	h := fakeTokenHost(nil, nil)
	mustSeal(t, h, dir, testTokenA)
	h.machineID = func() string { return "fedcba9876543210fedcba9876543210" }

	if _, err := resolveAgentToken(context.Background(), h, dir); err == nil || !strings.Contains(err.Error(), "cannot be opened") {
		t.Fatalf("a seal that does not open, with no env token, must stop the agent; got %v", err)
	}

	env := fakeTokenHost(map[string]string{agentTokenEnv: testTokenB}, nil)
	env.machineID = h.machineID
	res, err := resolveAgentToken(context.Background(), env, dir)
	if err != nil || res.Source != tokenSourceEnv || res.SealErr == nil || !res.NeedsSeal() {
		t.Fatalf("the env token must stand in for a broken seal and be re-sealed: %+v, %v", res, err)
	}
}

func TestLogTokenSourceDeprecationWarning(t *testing.T) {
	cases := []struct {
		name string
		res  resolvedToken
		want string
		none bool
	}{
		{name: "env token is deprecated", res: resolvedToken{Token: testTokenA, Source: tokenSourceEnv, Sealable: true, EnvSet: true}, want: "deprecated"},
		{name: "env token replaces seal", res: resolvedToken{Token: testTokenA, Source: tokenSourceEnv, Sealable: true, EnvSet: true, EnvReplacesSeal: true}, want: "differs from the sealed token"},
		{name: "env token left over after sealing", res: resolvedToken{Token: testTokenA, Source: tokenSourceSealed, EnvSet: true}, want: "set but not used"},
		{name: "file source is quiet", res: resolvedToken{Token: testTokenA, Source: tokenSourceCredential}, none: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			logTokenSource(slog.New(slog.NewTextHandler(&buf, nil)), tc.res)
			out := buf.String()
			if strings.Contains(out, testTokenA) {
				t.Fatalf("the log leaks the token: %s", out)
			}
			if !strings.Contains(out, tokenFingerprint(testTokenA)) {
				t.Fatalf("the log should name the token's fingerprint: %s", out)
			}
			if tc.none {
				if strings.Contains(out, "level=WARN") {
					t.Fatalf("expected no warning, got %s", out)
				}
				return
			}
			if !strings.Contains(out, "level=WARN") || !strings.Contains(out, tc.want) {
				t.Fatalf("expected a warning containing %q, got %s", tc.want, out)
			}
		})
	}
}

func TestSealRoundTripAESGCM(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	h := fakeTokenHost(nil, nil)
	if scheme := mustSeal(t, h, dir, " "+testTokenA+"\n"); scheme != tokenSchemeAESGCM {
		t.Fatalf("scheme = %s, want %s", scheme, tokenSchemeAESGCM)
	}
	raw, err := os.ReadFile(filepath.Join(dir, tokenSealName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, tokenSaltName)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the salt belongs inside the seal now, yet %s exists: %v", tokenSaltName, err)
	}
	if bytes.Contains(raw, []byte(testTokenA)) || bytes.Contains(raw, []byte("0123456789abcdef")) {
		t.Fatalf("the seal holds the token in plain text: %s", raw)
	}
	var seal tokenSealFile
	if err := json.Unmarshal(raw, &seal); err != nil || !seal.MachineBound {
		t.Fatalf("seal header = %+v, %v; want a machine-bound seal", seal, err)
	}
	tok, info, warnings, err := openTokenSeal(context.Background(), h, dir)
	if err != nil || tok != testTokenA || info.Scheme != tokenSchemeAESGCM || !info.MachineBound || len(warnings) != 0 {
		t.Fatalf("open = %q %+v %v %v", tok, info, warnings, err)
	}

	mustSeal(t, h, dir, testTokenB)
	if tok, _, _, err := openTokenSeal(context.Background(), h, dir); err != nil || tok != testTokenB {
		t.Fatalf("re-sealing must replace the token: %q %v", tok, err)
	}
}

func TestSealFilePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix modes do not apply on Windows")
	}
	dir := t.TempDir()
	h := fakeTokenHost(nil, nil)
	mustSeal(t, h, dir, testTokenA)
	if fi, err := os.Stat(filepath.Join(dir, tokenSealName)); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("the seal: %v %v, want mode 0600", fi, err)
	}
	leftovers, err := filepath.Glob(filepath.Join(dir, ".token*"))
	if err != nil || len(leftovers) != 0 {
		t.Fatalf("temporary files left behind: %v %v", leftovers, err)
	}

	sealPath := filepath.Join(dir, tokenSealName)
	if err := os.Chmod(sealPath, 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, warnings, err := openTokenSeal(context.Background(), h, dir)
	if err != nil || len(warnings) != 1 || !strings.Contains(warnings[0], "0644") {
		t.Fatalf("a world-readable seal should open with a warning: %v %v", warnings, err)
	}
	if fi, err := os.Stat(sealPath); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("the seal was not tightened back to 0600: %v %v", fi, err)
	}

	if err := os.Remove(sealPath); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "elsewhere")
	if err := os.WriteFile(target, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, sealPath); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := openTokenSeal(context.Background(), h, dir); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("a symlinked seal must be refused, got %v", err)
	}
}

func TestSealIsMachineBound(t *testing.T) {
	dir := t.TempDir()
	h := fakeTokenHost(nil, nil)
	mustSeal(t, h, dir, testTokenA)

	other := h
	other.machineID = func() string { return "machine-two" }
	if _, _, _, err := openTokenSeal(context.Background(), other, dir); err == nil {
		t.Fatal("a seal must not open under another machine id")
	}

	none := h
	none.machineID = func() string { return "" }
	if _, _, _, err := openTokenSeal(context.Background(), none, dir); err == nil {
		t.Fatal("a machine-bound seal must not open where there is no machine id")
	}

	sealPath := filepath.Join(dir, tokenSealName)
	raw, err := os.ReadFile(sealPath)
	if err != nil {
		t.Fatal(err)
	}
	var seal tokenSealFile
	if err := json.Unmarshal(raw, &seal); err != nil {
		t.Fatal(err)
	}
	seal.MachineBound = false
	tampered, err := json.Marshal(seal)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sealPath, tampered, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := openTokenSeal(context.Background(), none, dir); err == nil {
		t.Fatal("clearing machineBound in the header must break the seal, not unbind it")
	}
}

func TestSealSystemdCredsScheme(t *testing.T) {
	dir := t.TempDir()
	var calls []string
	h := fakeTokenHost(nil, nil)
	h.creds = fakeCreds(&calls)
	if scheme := mustSeal(t, h, dir, testTokenA); scheme != tokenSchemeSystemdCreds {
		t.Fatalf("scheme = %s, want %s", scheme, tokenSchemeSystemdCreds)
	}
	if _, err := os.Stat(filepath.Join(dir, tokenSaltName)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a systemd-creds seal needs no salt; stat = %v", err)
	}
	tok, info, _, err := openTokenSeal(context.Background(), h, dir)
	if err != nil || tok != testTokenA || info.Scheme != tokenSchemeSystemdCreds {
		t.Fatalf("open = %q %+v %v", tok, info, err)
	}
	const open = "decrypt --name=mcharbor_agent_token - -"
	want := []string{"encrypt --name=mcharbor_agent_token --tpm2-pcrs= - -", open, open} // sealed, verified, opened
	if strings.Join(calls, "|") != strings.Join(want, "|") {
		t.Fatalf("systemd-creds calls = %q, want %q", calls, want)
	}

	h.creds = nil
	if _, _, _, err := openTokenSeal(context.Background(), h, dir); err == nil || !strings.Contains(err.Error(), "systemd-creds") {
		t.Fatalf("a systemd-creds seal without systemd-creds must say so, got %v", err)
	}
}

// TestSealNeverKeepsACredentialThatDoesNotOpen: systemd 252 with a TPM writes a credential nothing
// can decrypt and exits 0. The host key is used instead, and with that broken too, aes-gcm.
func TestSealNeverKeepsACredentialThatDoesNotOpen(t *testing.T) {
	for _, c := range []struct {
		name, scheme string
		hostKeyWorks bool
	}{{"host key opens", tokenSchemeSystemdCreds, true}, {"nothing opens", tokenSchemeAESGCM, false}} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			var calls []string
			good := fakeCreds(&calls)
			h := fakeTokenHost(nil, nil)
			h.creds = func(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
				if args[0] == "encrypt" && (!c.hostKeyWorks || slices.Contains(args, "--tpm2-pcrs=")) {
					return []byte("unopenable"), nil
				}
				if string(stdin) == "unopenable" {
					return nil, errors.New("TPM2 PCR bank invalid or not supported")
				}
				return good(ctx, stdin, args...)
			}
			if scheme := mustSeal(t, h, dir, testTokenA); scheme != c.scheme {
				t.Fatalf("scheme = %s, want %s", scheme, c.scheme)
			}
			if tok, _, _, err := openTokenSeal(context.Background(), h, dir); err != nil || tok != testTokenA {
				t.Fatalf("open = %q %v", tok, err)
			}
		})
	}
}

func TestSealFallsBackWhenSystemdCredsFails(t *testing.T) {
	dir := t.TempDir()
	h := fakeTokenHost(nil, nil)
	h.creds = func(context.Context, []byte, ...string) ([]byte, error) { return nil, errors.New("no host key") }
	if scheme := mustSeal(t, h, dir, testTokenA); scheme != tokenSchemeAESGCM {
		t.Fatalf("scheme = %s, want the aes-gcm fallback", scheme)
	}
	if tok, _, _, err := openTokenSeal(context.Background(), h, dir); err != nil || tok != testTokenA {
		t.Fatalf("open = %q %v", tok, err)
	}
}

func TestForgetAgentToken(t *testing.T) {
	dir := t.TempDir()
	h := fakeTokenHost(nil, nil)
	mustSeal(t, h, dir, testTokenA)
	removed, err := forgetAgentToken(dir)
	if err != nil || !removed {
		t.Fatalf("forget = %v %v", removed, err)
	}
	for _, name := range []string{tokenSealName, tokenSaltName} {
		if _, err := os.Stat(filepath.Join(dir, name)); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s survived forget: %v", name, err)
		}
	}
	if removed, err := forgetAgentToken(dir); err != nil || removed {
		t.Fatalf("a second forget = %v %v, want false, nil", removed, err)
	}
	if _, err := resolveAgentToken(context.Background(), h, dir); !errors.Is(err, errNoAgentToken) {
		t.Fatalf("after forget, with no other source, resolve = %v", err)
	}
}

func TestAdoptAgentTokenSealsOnlyEnvTokens(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	h := fakeTokenHost(nil, nil)

	dir := t.TempDir()
	adoptAgentToken(context.Background(), h, dir, resolvedToken{Token: testTokenA, Source: tokenSourceCredential}, logger)
	if _, err := os.Stat(filepath.Join(dir, tokenSealName)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a credential-sourced token must not be copied into a seal: %v", err)
	}

	adoptAgentToken(context.Background(), h, dir, resolvedToken{Token: testTokenA, Source: tokenSourceEnv, Sealable: true}, logger)
	if tok, _, _, err := openTokenSeal(context.Background(), h, dir); err != nil || tok != testTokenA {
		t.Fatalf("an env-sourced token must be sealed after it authenticates: %q %v", tok, err)
	}
}

func TestTokenCLI(t *testing.T) {
	dir := t.TempDir()
	h := fakeTokenHost(map[string]string{"MCHARBOR_DATA_DIR": dir}, nil)
	run := func(stdin string, args ...string) (int, string, string) {
		var out, errOut bytes.Buffer
		code := runTokenCLIWith(context.Background(), args, h, strings.NewReader(stdin), &out, &errOut)
		return code, out.String(), errOut.String()
	}

	if code, _, _ := run("", "status"); code != 1 {
		t.Fatalf("status with no token = %d, want 1", code)
	}
	if code, _, stderr := run("", "seal"); code != 1 || !strings.Contains(stderr, "no agent token") {
		t.Fatalf("seal with no source = %d %q", code, stderr)
	}
	code, stdout, _ := run(testTokenA+"\n", "seal", "--stdin")
	if code != 0 || !strings.Contains(stdout, tokenFingerprint(testTokenA)) || strings.Contains(stdout, testTokenA) {
		t.Fatalf("seal --stdin = %d %q", code, stdout)
	}
	code, stdout, _ = run("", "status")
	if code != 0 || !strings.Contains(stdout, "at start:  sealed") || strings.Contains(stdout, testTokenA) {
		t.Fatalf("status after seal = %d %q", code, stdout)
	}
	if code, _, _ := run("", "forget"); code != 2 {
		t.Fatalf("forget without --yes = %d, want 2", code)
	}
	if code, _, _ := run("", "forget", "--yes"); code != 0 {
		t.Fatalf("forget --yes = %d", code)
	}
	if _, err := os.Stat(filepath.Join(dir, tokenSealName)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("forget left the seal: %v", err)
	}
	if code, _, _ := run("", "help"); code != 0 {
		t.Fatalf("help = %d, want 0", code)
	}
	if code, _, _ := run(""); code != 2 {
		t.Fatalf("no command = %d, want 2", code)
	}
	if code, _, _ := run("", "bogus"); code != 2 {
		t.Fatalf("unknown command = %d, want 2", code)
	}
}

func TestTokenCLIArgs(t *testing.T) {
	if args, ok := tokenCLIArgs([]string{"/usr/local/bin/mcharbor-agent", "token", "status"}); !ok || len(args) != 1 || args[0] != "status" {
		t.Fatalf("tokenCLIArgs = %v %v", args, ok)
	}
	if _, ok := tokenCLIArgs([]string{"/usr/local/bin/mcharbor", "token", "status"}); ok {
		t.Fatal("the mcharbor CLI link must not be taken for the agent's token command")
	}
	if _, ok := tokenCLIArgs([]string{"mcharbor-agent"}); ok {
		t.Fatal("a bare start is not a token command")
	}
}
