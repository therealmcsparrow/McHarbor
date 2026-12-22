// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor-agent/internal/errlog"
)

// Where the agent token can come from, in the order resolveAgentToken tries them.
const (
	tokenSourceFile       = "MCHARBOR_AGENT_TOKEN_FILE" //nolint:gosec // G101 false positive: a name or label, not a credential
	tokenSourceSecret     = "secret file"               //nolint:gosec // G101 false positive: a name or label, not a credential
	tokenSourceCredential = "systemd credential"        //nolint:gosec // G101 false positive: a name or label, not a credential
	tokenSourceSealed     = "sealed"                    //nolint:gosec // G101 false positive: a name or label, not a credential
	tokenSourceEnv        = "MCHARBOR_AGENT_TOKEN"      //nolint:gosec // G101 false positive: a name or label, not a credential
)

// The names an operator or installer hands the token over by. The credential name is the one
// LoadCredential= and LoadCredentialEncrypted= use, and the secret path is where both Docker and
// Compose secrets mount a secret called mcharbor_agent_token.
const (
	agentTokenEnv            = "MCHARBOR_AGENT_TOKEN"              //nolint:gosec // G101 false positive: a name or label, not a credential
	agentTokenFileEnv        = "MCHARBOR_AGENT_TOKEN_FILE"         //nolint:gosec // G101 false positive: a name or label, not a credential
	agentTokenCredentialName = "mcharbor_agent_token"              //nolint:gosec // G101 false positive: a name or label, not a credential
	agentTokenSecretPath     = "/run/secrets/mcharbor_agent_token" //nolint:gosec // G101 false positive: a name or label, not a credential
	credentialsDirectoryEnv  = "CREDENTIALS_DIRECTORY"
)

// The seal lives in the agent's data directory. token.salt is only read, for seals written before
// the salt moved inside the seal; it is removed whenever the seal is rewritten or forgotten.
const (
	tokenSealName = "token.sealed" //nolint:gosec // G101 false positive: a name or label, not a credential
	tokenSaltName = "token.salt"   //nolint:gosec // G101 false positive: a name or label, not a credential
)

// Bounds: a token is "agt_" plus 32 hex characters today, so 512 leaves room for any future
// format; a seal or token file larger than tokenFileMax is not one this agent wrote.
const (
	tokenMaxLen         = 512
	tokenFileMax        = 64 << 10
	tokenSealVersion    = 1
	tokenSaltLen        = 32
	tokenSealCmdTimeout = 15 * time.Second
	tokenSupersedesMax  = 16
)

// Seal schemes. systemd-creds hands the token to systemd's own credential encryption (the host
// key, plus the TPM2 when there is one); dpapi is Windows' own data protection, tied to the account the
// agent runs as; aes-gcm is the fallback every other agent can do.
const (
	tokenSchemeSystemdCreds = "systemd-creds" //nolint:gosec // G101 false positive: a name or label, not a credential
	tokenSchemeDPAPI        = "dpapi"         //nolint:gosec // G101 false positive: a name or label, not a credential
	tokenSchemeAESGCM       = "aes-gcm"       //nolint:gosec // G101 false positive: a name or label, not a credential
)

// tokenSealHKDFSalt and tokenSealAAD pin the aes-gcm key and ciphertext to this purpose, so the
// same machine material can never open some other McHarbor blob or the other way round.
const (
	tokenSealHKDFSalt = "mcharbor-agent/token-seal/v1" //nolint:gosec // G101 false positive: a name or label, not a credential
	tokenSealAAD      = "mcharbor-agent token seal v1" //nolint:gosec // G101 false positive: a name or label, not a credential
)

// errNoAgentToken is returned when no source holds a token at all.
var errNoAgentToken = errors.New("no agent token: set MCHARBOR_AGENT_TOKEN_FILE, mount the mcharbor_agent_token " +
	"secret or systemd credential, seal one with `mcharbor-agent token seal --stdin`, or set MCHARBOR_AGENT_TOKEN")

// errCredMismatch marks a credential that did not give the token back.
var errCredMismatch = errors.New("the decrypted credential is not the token")

// errSealUnsupported is returned where the agent cannot protect a seal: a Windows account without data
// protection, since a file's access list there is inherited and not the agent's to control.
var errSealUnsupported = errors.New("sealing the agent token is not possible for this Windows account; put the token in a file " +
	"only the agent's account can read and point MCHARBOR_AGENT_TOKEN_FILE at it")

// tokenHost is everything token sourcing and sealing touches outside the process. The fields are
// functions so a test drives each source, and the systemd-creds round trip, without the real host.
type tokenHost struct {
	getenv   func(string) string
	readFile func(string) ([]byte, error)
	// creds runs systemd-creds with stdin and returns its stdout. Nil means systemd-creds is not
	// usable here, and aes-gcm is the only scheme.
	creds func(ctx context.Context, stdin []byte, args ...string) ([]byte, error)
	// machineID is the stable per-machine identifier bound into an aes-gcm seal, or "" when the
	// agent runs in a container (where /etc/machine-id belongs to the image) or has none.
	machineID func() string
	// checkPerms is false on Windows, where Unix modes and owners mean nothing.
	checkPerms bool
	// dpapi protects or opens a blob for the account the agent runs as; nil anywhere but on Windows,
	// where it is the only scheme.
	dpapi *dpapiFuncs
	// canSeal is false where no scheme can protect a seal: see errSealUnsupported.
	canSeal bool
	// persistent reports whether what is written to dir survives the agent being recreated; nil means yes.
	persistent func(dir string) bool
	// installKind is InstallKindNative or InstallKindContainer, for status output.
	installKind string
}

// newTokenHost binds token handling to the real host.
func newTokenHost() tokenHost {
	kind := detectInstallKind()
	h := tokenHost{
		getenv:      os.Getenv,
		readFile:    readBoundedFile,
		machineID:   func() string { return "" },
		checkPerms:  runtime.GOOS != "windows",
		dpapi:       hostDPAPI(),
		persistent:  func(dir string) bool { return kind != InstallKindContainer || onOwnMount(dir) },
		canSeal:     runtime.GOOS != "windows" || hostDPAPI() != nil,
		installKind: kind,
	}
	if kind == InstallKindNative {
		h.machineID = readMachineID
	}
	if kind == InstallKindNative && systemdCredsUsable() {
		h.creds = runSystemdCreds
	}
	return h
}

// systemdCredsUsable reports whether the agent can encrypt with systemd-creds: a systemd host,
// the tool on PATH, and root, since the host key under /var/lib/systemd is readable by root only.
func systemdCredsUsable() bool {
	if runtime.GOOS != "linux" || os.Geteuid() != 0 {
		return false
	}
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return false
	}
	_, err := exec.LookPath("systemd-creds")
	return err == nil
}

// runSystemdCreds runs systemd-creds with a minimal environment, so the token in this process's
// environment is never inherited by the child. Stdout is never put into an error: on decrypt it
// is the token itself.
func runSystemdCreds(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
	runCtx, cancel := context.WithTimeout(ctx, tokenSealCmdTimeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(runCtx, "systemd-creds", args...)
	cmd.Stdin = bytes.NewReader(stdin)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "LC_ALL=C", "SYSTEMD_COLORS=0"}
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return nil, fmt.Errorf("systemd-creds %s: %w: %s", args[0], err, msg)
	}
	return stdout.Bytes(), nil
}

// readMachineID reads the systemd machine id, falling back to the D-Bus copy older hosts keep.
// Anything but 32 hex digits ("uninitialized" on a first boot, an empty file in an image) is no
// id at all: binding to it would lose the seal the moment systemd fills it in.
func readMachineID() string {
	for _, p := range []string{"/etc/machine-id", "/var/lib/dbus/machine-id"} {
		if raw, err := os.ReadFile(p); err == nil {
			if id := strings.TrimSpace(string(raw)); validMachineID(id) {
				return id
			}
		}
	}
	return ""
}

// validMachineID reports whether id has the machine-id(5) shape: 32 lowercase hex digits.
func validMachineID(id string) bool {
	if len(id) != 32 {
		return false
	}
	for _, r := range id {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

// readBoundedFile reads a token-sized file, refusing a directory (what Docker leaves at a bind
// mount whose source file was missing) and anything larger than tokenFileMax.
func readBoundedFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer errlog.Close(f)
	if fi, err := f.Stat(); err == nil && fi.IsDir() {
		return nil, fmt.Errorf("%s is a directory, not a token file; a bind mount whose source file did not exist "+
			"leaves an empty directory there", path)
	}
	raw, err := io.ReadAll(io.LimitReader(f, tokenFileMax+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > tokenFileMax {
		return nil, fmt.Errorf("%s is larger than %d bytes", path, tokenFileMax)
	}
	return raw, nil
}

// normalizeAgentToken trims the newline a token file usually ends with and refuses anything
// that could not be a token: empty, oversized, or holding whitespace or control characters.
func normalizeAgentToken(raw string) (string, error) {
	tok := strings.TrimSpace(raw)
	if tok == "" {
		return "", errors.New("the token is empty")
	}
	if len(tok) > tokenMaxLen {
		return "", fmt.Errorf("the token is longer than %d characters", tokenMaxLen)
	}
	for _, r := range tok {
		if r <= ' ' || r == 0x7f {
			return "", errors.New("the token holds whitespace or control characters")
		}
	}
	return tok, nil
}

// tokenFingerprint names a token in logs and status output without revealing it.
func tokenFingerprint(tok string) string {
	sum := sha256.Sum256([]byte(tok))
	return "sha256:" + hex.EncodeToString(sum[:6])
}

// tokenDigest is the full SHA-256 of a token, recorded in a seal's supersedes list.
func tokenDigest(tok string) string {
	sum := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(sum[:])
}

// scrubAgentSecrets returns env without the variables that carry or locate the agent token, so
// a child process (compose, buildx, a host shell) never inherits them.
func scrubAgentSecrets(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		switch name {
		case agentTokenEnv, agentTokenFileEnv, credentialsDirectoryEnv:
			continue
		}
		out = append(out, kv)
	}
	return out
}

// resolvedToken is the token the agent will authenticate with and where it came from.
type resolvedToken struct {
	Token  string
	Source string
	// Path is the file the token was read from, for the file sources and the seal.
	Path string
	// Scheme is the seal's scheme when Source is tokenSourceSealed.
	Scheme string
	// EnvSet reports that MCHARBOR_AGENT_TOKEN is set, whatever source won.
	EnvSet bool
	// EnvReplacesSeal reports that a working seal exists but MCHARBOR_AGENT_TOKEN differs from it.
	EnvReplacesSeal bool
	// EnvStale reports that MCHARBOR_AGENT_TOKEN holds a token the seal has since replaced.
	EnvStale bool
	// FileStale names the token file or credential whose token the seal has since replaced.
	FileStale string
	// Sealable is false where no seal can be written: see errSealUnsupported.
	Sealable bool
	// SealErr is why an existing seal could not be opened, when the env token stood in for it.
	SealErr error
	// Warnings are non-fatal findings about the seal file, such as permissions that were tightened.
	Warnings []string
}

// NeedsSeal reports whether a successful connection should write the token into the seal: only
// a token that came from the environment, the source this feature exists to retire, and only
// where a seal can be protected.
func (r resolvedToken) NeedsSeal() bool { return r.Source == tokenSourceEnv && r.Sealable }

// resolveAgentToken picks the token to authenticate with. Order: MCHARBOR_AGENT_TOKEN_FILE, the
// /run/secrets file, the systemd credential, the seal, then MCHARBOR_AGENT_TOKEN. A source that is
// present but unusable is an error rather than a fall-through, so a broken secret never silently
// hands over to an older token. A token the seal records as superseded loses to it wherever it comes from:
// that is what McHarbor rotated. Against a seal, MCHARBOR_AGENT_TOKEN wins only when it is new to
// the seal: a token the seal records as superseded is stale and loses, any other differing token
// is a regenerated one pasted into the unit or compose file and is sealed once it authenticates.
func resolveAgentToken(ctx context.Context, h tokenHost, dataDir string) (resolvedToken, error) {
	res, found, err := resolveTokenFiles(h)
	if err != nil {
		return res, err
	}
	if found {
		return res.unlessSuperseded(ctx, h, dataDir), nil
	}
	envTok := strings.TrimSpace(h.getenv(agentTokenEnv))

	sealPath := filepath.Join(dataDir, tokenSealName)
	sealed, info, warnings, sealErr := openTokenSeal(ctx, h, dataDir)
	res.Warnings = warnings
	switch {
	case sealErr == nil && (envTok == "" || envTok == sealed):
		res.Token, res.Source, res.Path, res.Scheme = sealed, tokenSourceSealed, sealPath, info.Scheme
		return res, nil
	case sealErr == nil && slices.Contains(info.Supersedes, tokenDigest(envTok)):
		res.Token, res.Source, res.Path, res.Scheme, res.EnvStale = sealed, tokenSourceSealed, sealPath, info.Scheme, true
		return res, nil
	case sealErr == nil:
		res.EnvReplacesSeal = true
	case errors.Is(sealErr, fs.ErrNotExist):
	case envTok == "":
		return res, fmt.Errorf("the token seal %s cannot be opened (%w); run `mcharbor-agent token seal --stdin` "+
			"with the environment's token, or set MCHARBOR_AGENT_TOKEN once to re-seal it", sealPath, sealErr)
	default:
		res.SealErr = sealErr
	}
	return res.fromEnv(envTok)
}

// unlessSuperseded returns the sealed token instead of r when the seal replaced r's token, so a rotated
// token wins over the one still in a unit's credential or a secret file. Any other file token wins: an
// operator put it there. A seal that does not open leaves r, as before.
func (r resolvedToken) unlessSuperseded(ctx context.Context, h tokenHost, dataDir string) resolvedToken {
	sealed, info, warnings, err := openTokenSeal(ctx, h, dataDir)
	if err != nil || !slices.Contains(info.Supersedes, tokenDigest(r.Token)) {
		return r
	}
	r.FileStale = r.Source
	r.Token, r.Source, r.Path, r.Scheme, r.Warnings = sealed, tokenSourceSealed, filepath.Join(dataDir, tokenSealName), info.Scheme, warnings
	return r
}

// resolveUnsealedToken is resolveAgentToken without the seal: what `token seal` seals.
func resolveUnsealedToken(h tokenHost) (resolvedToken, error) {
	res, found, err := resolveTokenFiles(h)
	if found || err != nil {
		return res, err
	}
	return res.fromEnv(strings.TrimSpace(h.getenv(agentTokenEnv)))
}

// resolveTokenFiles tries the three file sources in order. found is false, with no error, when
// none of them is configured.
func resolveTokenFiles(h tokenHost) (resolvedToken, bool, error) {
	res := resolvedToken{EnvSet: strings.TrimSpace(h.getenv(agentTokenEnv)) != "", Sealable: h.canSeal}
	if p := strings.TrimSpace(h.getenv(agentTokenFileEnv)); p != "" {
		r, err := res.fromFile(h, tokenSourceFile, p, true)
		return r, true, err
	}
	if r, ok, err := res.fromOptionalFile(h, tokenSourceSecret, agentTokenSecretPath); ok || err != nil {
		return r, true, err
	}
	if dir := strings.TrimSpace(h.getenv(credentialsDirectoryEnv)); dir != "" {
		if r, ok, err := res.fromOptionalFile(h, tokenSourceCredential, filepath.Join(dir, agentTokenCredentialName)); ok || err != nil {
			return r, true, err
		}
	}
	return res, false, nil
}

// fromEnv takes the token from MCHARBOR_AGENT_TOKEN, the last source.
func (r resolvedToken) fromEnv(envTok string) (resolvedToken, error) {
	if envTok == "" {
		return r, errNoAgentToken
	}
	tok, err := normalizeAgentToken(envTok)
	if err != nil {
		return r, fmt.Errorf("MCHARBOR_AGENT_TOKEN: %w", err)
	}
	r.Token, r.Source = tok, tokenSourceEnv
	return r, nil
}

// fromFile reads a token from path. required is true for MCHARBOR_AGENT_TOKEN_FILE, which the
// operator named explicitly, so a missing file there is an error too.
func (r resolvedToken) fromFile(h tokenHost, source, path string, required bool) (resolvedToken, error) {
	raw, err := h.readFile(path)
	if err != nil {
		if !required && errors.Is(err, fs.ErrNotExist) {
			return r, err
		}
		return r, fmt.Errorf("reading the agent token from %s (%s): %w", path, source, err)
	}
	tok, err := normalizeAgentToken(string(raw))
	if err != nil {
		return r, fmt.Errorf("the agent token in %s (%s): %w", path, source, err)
	}
	r.Token, r.Source, r.Path = tok, source, path
	return r, nil
}

// fromOptionalFile is fromFile for a conventional location: ok is false, with no error, when the
// file simply is not there.
func (r resolvedToken) fromOptionalFile(h tokenHost, source, path string) (resolvedToken, bool, error) {
	out, err := r.fromFile(h, source, path, false)
	if errors.Is(err, fs.ErrNotExist) {
		return r, false, nil
	}
	return out, err == nil, err
}

// tokenSealFile is the on-disk seal. Data is the systemd-creds output, or the aes-gcm ciphertext.
type tokenSealFile struct {
	Version int    `json:"v"`
	Scheme  string `json:"scheme"`
	// MachineBound records that the aes-gcm key mixed in the machine id, so a seal moved to
	// another machine, or a cloned one that regenerated its id, fails to open instead of working.
	MachineBound bool `json:"machineBound,omitempty"`
	// Salt is the aes-gcm key salt. Seals written before it moved here keep it in token.salt.
	Salt  string `json:"salt,omitempty"`
	Nonce string `json:"nonce,omitempty"`
	Data  string `json:"data"`
	// Supersedes lists the SHA-256 of tokens this seal replaced, so a stale MCHARBOR_AGENT_TOKEN
	// left in a unit cannot win over the newer sealed token.
	Supersedes []string `json:"supersedes,omitempty"`
}

// sealInfo is what openTokenSeal reports about a seal besides the token.
type sealInfo struct {
	Scheme       string
	MachineBound bool
	Supersedes   []string
}

// sealAgentToken writes tok into dataDir's seal, using systemd-creds when the host offers it and
// aes-gcm otherwise, and returns the scheme it used. The write is atomic and the file is 0600. The
// token the seal held before, and any token in also, are recorded as superseded.
func sealAgentToken(ctx context.Context, h tokenHost, dataDir, tok string, also ...string) (string, error) {
	if !h.canSeal {
		return "", errSealUnsupported
	}
	tok, err := normalizeAgentToken(tok)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return "", fmt.Errorf("creating %s: %w", dataDir, err)
	}
	if err := checkDataDir(h, dataDir); err != nil {
		return "", err
	}
	supersedes := supersededBy(ctx, h, dataDir, tok, also)

	var seal tokenSealFile
	var credsErr error
	if h.dpapi != nil {
		if seal, err = sealDPAPI(h, tok); err != nil {
			return "", err // aes-gcm would leave the file's access list as the only protection
		}
	}
	if h.creds != nil {
		out, err := sealSystemdCreds(ctx, h, tok)
		if err == nil {
			seal = tokenSealFile{Version: tokenSealVersion, Scheme: tokenSchemeSystemdCreds, Data: base64.StdEncoding.EncodeToString(out)}
		} else {
			credsErr = err
		}
	}
	if seal.Scheme == "" {
		seal, err = sealAESGCM(h, tok)
		if err != nil {
			return "", errors.Join(err, credsErr)
		}
	}
	seal.Supersedes = supersedes
	body, err := json.Marshal(seal)
	if err != nil {
		return "", fmt.Errorf("encoding the token seal: %w", err)
	}
	if err := writeFileAtomic0600(dataDir, tokenSealName, body); err != nil {
		return "", err
	}
	if err := os.Remove(filepath.Join(dataDir, tokenSaltName)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return seal.Scheme, fmt.Errorf("removing the old token salt: %w", err)
	}
	return seal.Scheme, nil
}

// dpapiFuncs is Windows data protection: what protect returns, unprotect opens only for the same account on
// the same machine.
type dpapiFuncs struct {
	protect, unprotect func([]byte) ([]byte, error)
}

// sealDPAPI protects tok for the agent's own Windows account, and returns the seal only once it has opened.
func sealDPAPI(h tokenHost, tok string) (tokenSealFile, error) {
	out, err := h.dpapi.protect([]byte(tok))
	if err != nil {
		return tokenSealFile{}, fmt.Errorf("protecting the token with Windows data protection: %w", err)
	}
	back, err := h.dpapi.unprotect(out)
	if err != nil || string(back) != tok {
		return tokenSealFile{}, fmt.Errorf("the protected token does not open again: %w", errors.Join(err, errCredMismatch))
	}
	return tokenSealFile{Version: tokenSealVersion, Scheme: tokenSchemeDPAPI, MachineBound: true, Data: base64.StdEncoding.EncodeToString(out)}, nil
}

// sealSystemdCreds encrypts tok with systemd-creds and returns the credential only once it has
// opened again: systemd 252 (Debian 12) on a host with a TPM writes one without PCRs that nothing
// can decrypt, and exits 0. The host key alone is tried next, which such a host does open.
func sealSystemdCreds(ctx context.Context, h tokenHost, tok string) ([]byte, error) {
	var errs []error
	// --tpm2-pcrs= with no value binds no PCRs: a firmware or Secure Boot change must not lock the
	// agent out of its own token.
	for _, key := range []string{"--tpm2-pcrs=", "--with-key=host"} {
		out, err := h.creds(ctx, []byte(tok), "encrypt", "--name="+agentTokenCredentialName, key, "-", "-")
		if err != nil {
			errs = append(errs, err)
			continue
		}
		back, err := h.creds(ctx, out, "decrypt", "--name="+agentTokenCredentialName, "-", "-")
		if err == nil && len(out) > 0 && string(back) == tok {
			return out, nil
		}
		errs = append(errs, fmt.Errorf("a credential made with %s does not open again: %w", key, errors.Join(err, errCredMismatch)))
	}
	return nil, errors.Join(errs...)
}

// supersededBy carries the current seal's supersedes list forward and adds the token it holds and
// every token in also that differs from tok, newest first, capped at tokenSupersedesMax.
func supersededBy(ctx context.Context, h tokenHost, dataDir, tok string, also []string) []string {
	var list []string
	add := func(t string) {
		t = strings.TrimSpace(t)
		if t == "" || t == tok {
			return
		}
		if d := tokenDigest(t); !slices.Contains(list, d) {
			list = append(list, d)
		}
	}
	for _, t := range also {
		add(t)
	}
	if prev, info, _, err := openTokenSeal(ctx, h, dataDir); err == nil {
		add(prev)
		for _, d := range info.Supersedes {
			if d != tokenDigest(tok) && !slices.Contains(list, d) {
				list = append(list, d)
			}
		}
	}
	if len(list) > tokenSupersedesMax {
		list = list[:tokenSupersedesMax]
	}
	return list
}

// sealAESGCM encrypts tok with a key derived from a fresh salt, kept inside the seal, and the
// machine id when there is one. Anyone who can read the seal on this machine can rebuild the key;
// what it prevents is the seal working anywhere else, and the token showing up in plain text.
func sealAESGCM(h tokenHost, tok string) (tokenSealFile, error) {
	salt := make([]byte, tokenSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return tokenSealFile{}, fmt.Errorf("generating the token salt: %w", err)
	}
	machineID := h.machineID()
	gcm, err := tokenSealCipher(salt, machineID)
	if err != nil {
		return tokenSealFile{}, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return tokenSealFile{}, fmt.Errorf("generating a nonce: %w", err)
	}
	seal := tokenSealFile{Version: tokenSealVersion, Scheme: tokenSchemeAESGCM, MachineBound: machineID != ""}
	ct := gcm.Seal(nil, nonce, []byte(tok), tokenSealAADFor(seal))
	seal.Salt = base64.StdEncoding.EncodeToString(salt)
	seal.Nonce = base64.StdEncoding.EncodeToString(nonce)
	seal.Data = base64.StdEncoding.EncodeToString(ct)
	return seal, nil
}

// tokenSealAADFor binds the header fields into the ciphertext, so flipping machineBound or the
// scheme in the file breaks the seal rather than changing how it is opened.
func tokenSealAADFor(s tokenSealFile) []byte {
	return fmt.Appendf(nil, "%s|%d|%s|%t", tokenSealAAD, s.Version, s.Scheme, s.MachineBound)
}

// tokenSealCipher derives the aes-gcm key with HKDF-SHA256 over the salt and machine id.
func tokenSealCipher(salt []byte, machineID string) (cipher.AEAD, error) {
	secret := append(append([]byte{}, salt...), machineID...)
	key, err := hkdf.Key(sha256.New, secret, []byte(tokenSealHKDFSalt), "agent token", 32)
	if err != nil {
		return nil, fmt.Errorf("deriving the seal key: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("creating the seal cipher: %w", err)
	}
	return cipher.NewGCM(block)
}

// openTokenSeal opens dataDir's seal. The error wraps fs.ErrNotExist when there is no seal. The
// seal is opened without following a symlink and checked on the open descriptor: it must be a
// regular file owned by this user, in a data directory nobody else can write; group or other
// permissions on it are removed and reported as a warning.
func openTokenSeal(ctx context.Context, h tokenHost, dataDir string) (string, sealInfo, []string, error) {
	path := filepath.Join(dataDir, tokenSealName)
	raw, warnings, err := readSealFile(h, dataDir, path)
	if err != nil {
		return "", sealInfo{}, warnings, err
	}
	var seal tokenSealFile
	if err := json.Unmarshal(raw, &seal); err != nil {
		return "", sealInfo{}, warnings, fmt.Errorf("%s is not a token seal: %w", path, err)
	}
	info := sealInfo{Scheme: seal.Scheme, MachineBound: seal.MachineBound, Supersedes: seal.Supersedes}
	if seal.Version != tokenSealVersion {
		return "", info, warnings, fmt.Errorf("%s has seal version %d; this agent reads version %d", path, seal.Version, tokenSealVersion)
	}
	data, err := base64.StdEncoding.DecodeString(seal.Data)
	if err != nil {
		return "", info, warnings, fmt.Errorf("%s: decoding the sealed data: %w", path, err)
	}
	var plain []byte
	switch seal.Scheme {
	case tokenSchemeSystemdCreds:
		if h.creds == nil {
			return "", info, warnings, errors.New("the seal was made by systemd-creds, which is not usable here (it needs a native agent running as root on a systemd host)")
		}
		plain, err = h.creds(ctx, data, "decrypt", "--name="+agentTokenCredentialName, "-", "-")
		if err != nil {
			return "", info, warnings, err
		}
	case tokenSchemeDPAPI:
		if h.dpapi == nil {
			return "", info, warnings, errors.New("the seal was made by Windows data protection, which exists only on Windows")
		}
		plain, err = h.dpapi.unprotect(data)
		if err != nil {
			return "", info, warnings, fmt.Errorf("the seal opens only for the Windows account that made it: %w", err)
		}
	case tokenSchemeAESGCM:
		plain, err = openAESGCM(h, dataDir, seal, data)
		if err != nil {
			return "", info, warnings, err
		}
	default:
		return "", info, warnings, fmt.Errorf("%s uses the unknown seal scheme %q", path, seal.Scheme)
	}
	tok, err := normalizeAgentToken(string(plain))
	if err != nil {
		return "", info, warnings, fmt.Errorf("the sealed token: %w", err)
	}
	return tok, info, warnings, nil
}

// readSealFile reads the seal through one descriptor opened without following symlinks, so the
// file checked is the file read.
func readSealFile(h tokenHost, dataDir, path string) ([]byte, []string, error) {
	f, err := openNoFollow(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil, err
		}
		if _, lerr := os.Lstat(path); lerr == nil {
			return nil, nil, fmt.Errorf("%s is not a regular file: %w", path, err)
		}
		return nil, nil, fmt.Errorf("opening %s: %w", path, err)
	}
	defer errlog.Close(f)
	fi, err := f.Stat()
	if err != nil {
		return nil, nil, fmt.Errorf("checking %s: %w", path, err)
	}
	if !fi.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("%s is not a regular file", path)
	}
	var warnings []string
	if h.checkPerms {
		if err := checkDataDir(h, dataDir); err != nil {
			return nil, nil, err
		}
		if !ownedByMe(fi) {
			return nil, nil, fmt.Errorf("%s is not owned by the user the agent runs as", path)
		}
		if fi.Mode().Perm()&0o077 != 0 {
			if err := f.Chmod(0o600); err != nil {
				return nil, nil, fmt.Errorf("%s is readable by other users and could not be made 0600: %w", path, err)
			}
			warnings = append(warnings, fmt.Sprintf("%s had mode %04o; it was reset to 0600", path, fi.Mode().Perm()))
		}
	}
	raw, err := io.ReadAll(io.LimitReader(f, tokenFileMax+1))
	if err != nil {
		return nil, warnings, fmt.Errorf("reading %s: %w", path, err)
	}
	if len(raw) > tokenFileMax {
		return nil, warnings, fmt.Errorf("%s is larger than %d bytes", path, tokenFileMax)
	}
	return raw, warnings, nil
}

// checkDataDir refuses a data directory that is not a directory owned by this user, or that group
// or others can write: anyone who can write there can swap the seal for one of their own.
func checkDataDir(h tokenHost, dataDir string) error {
	if !h.checkPerms {
		return nil
	}
	fi, err := os.Stat(dataDir)
	if err != nil {
		return fmt.Errorf("checking the data directory %s: %w", dataDir, err)
	}
	if !fi.IsDir() {
		return fmt.Errorf("the data directory %s is not a directory", dataDir)
	}
	if !ownedByMe(fi) {
		return fmt.Errorf("the data directory %s is not owned by the user the agent runs as; the token seal is refused there", dataDir)
	}
	if fi.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("the data directory %s is writable by group or others (mode %04o); the token seal is refused there", dataDir, fi.Mode().Perm())
	}
	return nil
}

// openAESGCM reverses sealAESGCM. A seal from before the salt moved inside it reads token.salt.
func openAESGCM(h tokenHost, dataDir string, seal tokenSealFile, ct []byte) ([]byte, error) {
	var salt []byte
	var err error
	if seal.Salt != "" {
		salt, err = base64.StdEncoding.DecodeString(seal.Salt)
		if err != nil {
			return nil, fmt.Errorf("decoding the seal salt: %w", err)
		}
	} else {
		salt, err = os.ReadFile(filepath.Join(dataDir, tokenSaltName))
		if err != nil {
			return nil, fmt.Errorf("reading the token salt: %w", errors.Join(err, errors.New("the seal cannot be opened without it")))
		}
	}
	if len(salt) != tokenSaltLen {
		return nil, fmt.Errorf("the token salt is %d bytes, not %d", len(salt), tokenSaltLen)
	}
	machineID := ""
	if seal.MachineBound {
		machineID = h.machineID()
		if machineID == "" {
			return nil, errors.New("the seal is bound to a machine id, and this machine has none")
		}
	}
	nonce, err := base64.StdEncoding.DecodeString(seal.Nonce)
	if err != nil {
		return nil, fmt.Errorf("decoding the seal nonce: %w", err)
	}
	gcm, err := tokenSealCipher(salt, machineID)
	if err != nil {
		return nil, err
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, errors.New("the seal nonce has the wrong length")
	}
	plain, err := gcm.Open(nil, nonce, ct, tokenSealAADFor(seal))
	if err != nil {
		return nil, errors.New("the seal does not open on this machine (a different machine id or salt, or a damaged file)")
	}
	return plain, nil
}

// writeFileAtomic0600 writes name in dir through a temporary file and a rename, so a crash never
// leaves a half-written seal, and the file is never readable by anyone else even for a moment.
func writeFileAtomic0600(dir, name string, data []byte) error {
	tmp, err := os.CreateTemp(dir, "."+name+".*")
	if err != nil {
		return fmt.Errorf("creating a temporary file in %s: %w", dir, err)
	}
	tmpName := tmp.Name()
	fail := func(err error) error {
		errlog.Log(tmp.Close())
		errlog.Log(os.Remove(tmpName))
		return err
	}
	if err := tmp.Chmod(0o600); err != nil && runtime.GOOS != "windows" {
		return fail(fmt.Errorf("restricting %s: %w", tmpName, err))
	}
	if _, err := tmp.Write(data); err != nil {
		return fail(fmt.Errorf("writing %s: %w", tmpName, err))
	}
	if err := tmp.Sync(); err != nil {
		return fail(fmt.Errorf("syncing %s: %w", tmpName, err))
	}
	if err := tmp.Close(); err != nil {
		errlog.Log(os.Remove(tmpName))
		return fmt.Errorf("closing %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, filepath.Join(dir, name)); err != nil {
		errlog.Log(os.Remove(tmpName))
		return fmt.Errorf("installing %s: %w", name, err)
	}
	return nil
}

// forgetAgentToken removes the seal and any old separate salt, and reports whether anything was
// there.
func forgetAgentToken(dataDir string) (bool, error) {
	removed := false
	for _, name := range []string{tokenSealName, tokenSaltName} {
		err := os.Remove(filepath.Join(dataDir, name))
		switch {
		case err == nil:
			removed = true
		case !errors.Is(err, fs.ErrNotExist):
			return removed, fmt.Errorf("removing %s: %w", name, err)
		}
	}
	return removed, nil
}
