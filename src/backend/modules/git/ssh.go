// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package git

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/egress"
	"github.com/therealmcsparrow/mcharbor/core/gitssh"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

// credentialMask is what every API response shows in place of a stored credential.
const credentialMask = "••••••••" //nolint:gosec // G101: the redaction placeholder, not a credential

// ErrSSHAuthMismatch refuses an SSH URL with a non-SSH auth type, or SSH key auth on an
// http(s) URL: either pairing would send a credential somewhere it cannot work.
var ErrSSHAuthMismatch = errors.New("git: SSH URLs need ssh_key auth and ssh_key auth needs an SSH URL")

// validAuthTypes is the closed set a repository may store.
var validAuthTypes = map[string]bool{"none": true, "token": true, "basic": true, "ssh_key": true}

// validateRepoAccess checks a repository's URL, auth type, pinned host keys and, when cred is
// non-nil, an SSH key opened with passphrase, before anything is stored.
func validateRepoAccess(url, authType, hostKeys string, cred *string, passphrase string) error {
	if err := gitssh.ValidateRemoteURL(url); err != nil {
		return err
	}
	if !validAuthTypes[authType] {
		return fmt.Errorf("%w: %s", ErrAuthUnsupported, authType)
	}
	pins, err := gitssh.ParseHostKeys(hostKeys)
	if err != nil {
		return err
	}
	isSSH := gitssh.IsSSHURL(url)
	if isSSH != (authType == "ssh_key") {
		return ErrSSHAuthMismatch
	}
	if !isSSH {
		return nil
	}
	if pins.Empty() {
		return gitssh.ErrHostKeyNotPinned
	}
	if cred != nil {
		if _, err := gitssh.ParsePrivateKeyWithPassphrase(*cred, passphrase); err != nil {
			return err
		}
	}
	return nil
}

// credentialForCheck returns the credential to validate on update: only a newly supplied one,
// because the stored one is already encrypted and was validated when it was saved.
func credentialForCheck(isNew bool, cred *string) *string {
	if isNew {
		return cred
	}
	return nil
}

// sshAuthFor builds pinned SSH auth for an ssh_key repository from its vault credential.
func (s *Service) sshAuthFor(ctx context.Context, repo *Repo) (*gitssh.Auth, error) {
	passphrase, err := s.passphraseFor(ctx, repo.ID)
	if err != nil {
		return nil, err
	}
	key, err := s.credentialFor(ctx, repo.ID)
	if err != nil {
		return nil, err
	}
	auth, err := gitssh.NewAuthWithPassphrase(repo.URL, key, passphrase, repo.HostKeys)
	if err != nil {
		return nil, fmt.Errorf("git: SSH access for %s: %w", repo.Name, err)
	}
	return auth, nil
}

// FetchHostKeys reads the host keys repoURL's server offers so the operator can confirm one;
// it stores nothing. Demo mode never contacts a remote.
func (s *Service) FetchHostKeys(ctx context.Context, repoURL string) ([]gitssh.OfferedKey, error) {
	if !remoteReachable() {
		return nil, ErrRemoteOffline
	}
	if err := gitssh.ValidateRemoteURL(repoURL); err != nil {
		return nil, err
	}
	if !gitssh.IsSSHURL(repoURL) {
		return nil, gitssh.ErrInvalidURL
	}
	return gitssh.FetchHostKeys(ctx, repoURL)
}

// accessCode maps a repository-access failure to the i18n code the operator can act on.
func accessCode(err error) (i18n.MsgCode, bool) {
	switch {
	case errors.Is(err, gitssh.ErrInvalidURL):
		return ErrGitSSHInvalidURL, true
	case errors.Is(err, gitssh.ErrHostKeyNotPinned), errors.Is(err, egress.ErrSSHNotPinned):
		return ErrGitSSHHostKeyNotPinned, true
	case errors.Is(err, gitssh.ErrInvalidHostKeys):
		return ErrGitSSHInvalidHostKeys, true
	case errors.Is(err, gitssh.ErrHostKeyMismatch):
		return ErrGitSSHHostKeyMismatch, true
	case errors.Is(err, gitssh.ErrNoKey):
		return ErrGitSSHKeyRequired, true
	case errors.Is(err, gitssh.ErrInvalidKey):
		return ErrGitSSHKeyInvalid, true
	case errors.Is(err, gitssh.ErrKeyPassphrase):
		return ErrGitSSHKeyPassphrase, true
	case errors.Is(err, ErrSSHAuthMismatch):
		return ErrGitSSHAuthMismatch, true
	case errors.Is(err, egress.ErrDestinationRefused):
		return ErrGitDestinationRefused, true
	case errors.Is(err, ErrAuthUnsupported):
		return ErrGitAuthUnsupported, true
	}
	return "", false
}

// trimmedHostKeys normalises pasted pins so stored text has no trailing blank lines.
func trimmedHostKeys(text string) string {
	return strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
}
