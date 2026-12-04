// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// OCISource is the "from OCI image" create source. The registry credential is a
// vault secret NAME, never a password: the browser only ever holds the name.
type OCISource struct {
	// Image is a registry reference such as ghcr.io/owner/app:1.2 or alpine@sha256:….
	Image string `json:"image"`
	// RegistrySecret names a vault secret whose value is "username:password".
	RegistrySecret string `json:"registrySecret,omitempty"`
	// RegistryID names a host registry row instead. The host resolves its login for the
	// requesting user, so the password never reaches the browser. Exclusive with RegistrySecret.
	RegistryID string `json:"registryId,omitempty"`
}

const (
	codeOCIImageInvalid = "err.ct.oci_image_invalid"
	codeOCISecretFormat = "err.ct.oci_secret_format"
	codeOCIAgentTooOld  = "err.ct.oci_agent_too_old"
	// codeOCISourceConflict is a create naming both a vault secret and a registry row.
	codeOCISourceConflict = "err.ct.oci_source_conflict"

	maxOCIRefLen        = 512
	maxSecretNameLength = 200

	// vaultFieldRegistry names what a vault read was for, in the secret's usage list.
	vaultFieldRegistry = "oci.registry"
)

// ErrAgentTooOldOCI means the host's agent ignored the OCI source, which is what an
// agent from before OCI creates does: it builds an empty container and reports success.
var ErrAgentTooOldOCI = errors.New("this container's host runs an agent too old to create a container from an OCI image")

// ociRefShape is a cheap screen that keeps whitespace, schemes and shell characters
// out of the request. The agent parses the reference properly and is the authority.
var ociRefShape = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@-]*$`)

// validateOCI checks the OCI source of a create.
func validateOCI(src *OCISource) error {
	if src == nil {
		return nil
	}
	image := strings.TrimSpace(src.Image)
	if image == "" || len(image) > maxOCIRefLen || !ociRefShape.MatchString(image) ||
		strings.Contains(image, "..") || strings.Contains(image, "://") {
		return invalid(codeOCIImageInvalid, "the image reference is empty or malformed")
	}
	if len(src.RegistrySecret) > maxSecretNameLength || strings.ContainsAny(src.RegistrySecret, "\r\n\x00") {
		return invalid(codeVaultNotFound, "the registry secret name is not usable")
	}
	if len(src.RegistryID) > maxSecretNameLength || strings.ContainsAny(src.RegistryID, "\r\n\x00") {
		return invalid(codeRegistryNotFound, "the registry id is not usable")
	}
	if strings.TrimSpace(src.RegistrySecret) != "" && strings.TrimSpace(src.RegistryID) != "" {
		return invalid(codeOCISourceConflict, "name a vault secret or a registry, not both")
	}
	return nil
}

// splitRegistrySecret reads a vault value of the form "username:password". The
// password may itself contain colons. A value with no colon or an empty username is
// refused rather than guessed at, since a wrong guess is a failed pull with the
// registry's unhelpful 401.
func splitRegistrySecret(value string) (string, string, error) {
	value = strings.TrimRight(value, "\r\n")
	user, password, ok := strings.Cut(value, ":")
	if !ok || user == "" || password == "" {
		return "", "", invalid(codeOCISecretFormat, "the registry secret must hold username:password")
	}
	return user, password, nil
}

// ociCredential resolves the registry credential for one create, as the requesting
// user may read it. resourceID is the new container's id, which the vault records as
// a use of the secret until the container is deleted.
func (s *Service) ociCredential(ctx context.Context, userID string, ct Container, src *OCISource) (string, string, error) {
	if registryID := strings.TrimSpace(src.RegistryID); registryID != "" {
		return s.registryCredential(ctx, userID, ct, registryID, strings.TrimSpace(src.Image))
	}
	name := strings.TrimSpace(src.RegistrySecret)
	if name == "" {
		return "", "", nil
	}
	if s.vault == nil {
		return "", "", ErrVaultUnavailable
	}
	if err := s.requireReveal(userID, ct.EnvironmentID); err != nil {
		return "", "", err
	}
	value, err := s.vault.Resolve(ctx, userID, ct.EnvironmentID, name, ct.ID, ct.Name, vaultFieldRegistry)
	if err != nil {
		return "", "", vaultError(err)
	}
	return splitRegistrySecret(value)
}

// materializeOCI asks the agent to pull the image and build the rootfs, then stores
// the init the agent chose. Without that the container could never start the image's
// entrypoint, because the agent builds the container afresh from the row on every start.
func (s *Service) materializeOCI(ctx context.Context, ct Container, image, username, password string) (*agentOCIResult, error) {
	spec, err := s.buildSpec(ctx, ct)
	if err != nil {
		return nil, err
	}
	spec.TemplatePath = ""

	reply, err := s.call(ctx, ct.EnvironmentID, msgCTCreate, &agentPayload{
		ContainerID: ct.ID,
		PoolID:      ct.PoolID,
		Spec:        spec,
		OCI:         &agentOCISource{Image: image, Username: username, Password: password},
	})
	if err != nil {
		return nil, err
	}
	if !reply.Success {
		return nil, agentError(reply)
	}
	if reply.OCIResult == nil {
		s.discardUnpopulated(ctx, ct)
		return nil, ErrAgentTooOldOCI
	}
	if err := s.storeInit(ctx, ct.ID, reply.OCIResult); err != nil {
		return nil, err
	}
	if err := s.storeSource(ctx, ct.ID, image, reply.OCIResult.Digest); err != nil {
		return nil, err
	}
	s.storeDetectedInit(ctx, ct.ID, reply.DetectedInit)
	for _, warning := range reply.OCIResult.Warnings {
		s.logger.Warn("system containers: an OCI image was mapped approximately",
			"container", ct.ID, "image", image, "warning", warning)
	}
	return reply.OCIResult, nil
}

// discardUnpopulated removes the empty container an agent that ignored the OCI
// source created, so a refusal leaves nothing behind on the host.
func (s *Service) discardUnpopulated(ctx context.Context, ct Container) {
	spec, err := s.buildSpec(ctx, ct)
	if err != nil {
		s.logger.Error("system containers: cleaning up a refused OCI create", "container", ct.ID, "error", err)
		return
	}
	if _, err := s.call(ctx, ct.EnvironmentID, msgCTDelete, &agentPayload{
		ContainerID: ct.ID, DeleteRootfs: true, Spec: spec,
	}); err != nil {
		s.logger.Error("system containers: cleaning up a refused OCI create", "container", ct.ID, "error", err)
	}
	s.discardDefinition(ctx, ct.ID)
}

// storeInit records the init system and command the agent chose for the image.
func (s *Service) storeInit(ctx context.Context, id string, result *agentOCIResult) error {
	argv, err := json.Marshal(result.InitArgv)
	if err != nil {
		return fmt.Errorf("encoding the init command: %w", err)
	}
	initSystem := result.InitSystem
	switch initSystem {
	case InitSystemd, InitOpenRC, InitNone:
	default:
		return fmt.Errorf("the agent chose an init system this does not support: %q", initSystem)
	}
	if _, err := s.db.Exec(ctx,
		`UPDATE plugin_addon_lxc_containers SET init_system = ?, init_argv = ?, updated_at = ? WHERE id = ?`,
		initSystem, string(argv), time.Now().UTC().Format(time.RFC3339Nano), id); err != nil {
		return fmt.Errorf("recording the image's init: %w", err)
	}
	return nil
}

// storeSource records the registry reference the rootfs was pulled from and the
// manifest digest the agent resolved it to, so the detail page can say what is inside.
func (s *Service) storeSource(ctx context.Context, id, image, digest string) error {
	if _, err := s.db.Exec(ctx,
		`UPDATE plugin_addon_lxc_containers SET oci_image = ?, oci_digest = ? WHERE id = ?`,
		image, digest, id); err != nil {
		return fmt.Errorf("recording the image source: %w", err)
	}
	return nil
}

// storeDetectedInit keeps what the agent found at /sbin/init. It is display only, so
// a failure to record it is logged rather than failing a create that already built.
func (s *Service) storeDetectedInit(ctx context.Context, id, detected string) {
	if detected == "" {
		return
	}
	if _, err := s.db.Exec(ctx,
		`UPDATE plugin_addon_lxc_containers SET detected_init = ? WHERE id = ?`, detected, id); err != nil {
		s.logger.Warn("system containers: recording the detected init", "container", id, "error", err)
	}
}

// OCIWarning is one thing the agent could not map from an image faithfully. Code
// is translated by the UI; Detail carries the variable name or the agent's own text.
type OCIWarning struct {
	Code   string `json:"code"`
	Detail string `json:"detail,omitempty"`
}

const (
	warnEnvSkipped = "env_skipped"
	warnNoShell    = "no_shell"
	warnOther      = "other"

	agentWarnEnvPrefix = "the image environment entry "
	agentWarnNoShell   = "the image has no /bin/sh"
)

// classifyOCIWarnings turns the agent's English sentences into codes. The agent has
// two warnings today; anything it adds later arrives as warnOther with its own text.
func classifyOCIWarnings(raw []string) []OCIWarning {
	var out []OCIWarning
	for _, text := range raw {
		switch {
		case strings.HasPrefix(text, agentWarnEnvPrefix):
			name := strings.TrimPrefix(text, agentWarnEnvPrefix)
			if end := strings.Index(name, " is not a valid"); end > 0 {
				name = strings.Trim(name[:end], `"`)
			}
			out = append(out, OCIWarning{Code: warnEnvSkipped, Detail: name})
		case strings.HasPrefix(text, agentWarnNoShell):
			out = append(out, OCIWarning{Code: warnNoShell})
		default:
			out = append(out, OCIWarning{Code: warnOther, Detail: text})
		}
	}
	return out
}

// materializeSource builds the rootfs from whichever source the request named and
// returns what the agent could only approximate.
func (s *Service) materializeSource(ctx context.Context, ct Container, req CreateRequest) ([]OCIWarning, error) {
	if req.OCI == nil {
		return nil, s.materialize(ctx, ct, req.ImageID)
	}
	username, password, err := s.ociCredential(ctx, req.requesterID, ct, req.OCI)
	if err != nil {
		return nil, err
	}
	result, err := s.materializeOCI(ctx, ct, strings.TrimSpace(req.OCI.Image), username, password)
	if err != nil {
		return nil, err
	}
	return classifyOCIWarnings(result.Warnings), nil
}

// refusedBeforeHost reports a create that was turned away before the agent built
// anything, so the row it wrote is discarded rather than left as a failed container.
func refusedBeforeHost(err error) bool {
	if _, rejected := validationCode(err); rejected {
		return true
	}
	for _, refusal := range []error{
		ErrAgentTooOldRootfs, ErrAgentTooOldOCI,
		ErrVaultUnavailable, ErrVaultDenied, ErrVaultRevealRequired, ErrVaultSecretNotFound,
		ErrRegistryUnavailable, ErrRegistryDenied, ErrRegistryNotFound, ErrRegistryHostMismatch,
	} {
		if errors.Is(err, refusal) {
			return true
		}
	}
	return false
}
