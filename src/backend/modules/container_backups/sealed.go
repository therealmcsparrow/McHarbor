// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
	coredocker "github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/helperctr"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/sealedarchive"
)

// sealedBackupKeyMissingCode is the disabled reason of a sealed option while no backup key is set.
// The secrets module owns and translates the code; it is named here, not registered twice.
const sealedBackupKeyMissingCode i18n.MsgCode = "err.sealed.backup_key_missing"

// sealedMountMaxBytes caps a sealed volume's tar in either direction. Sealed volumes hold secret
// files, so the bound is generous, and it keeps the staged plaintext in memory, never on disk.
const sealedMountMaxBytes = 64 << 20

// sealedRestorePurpose and sealedRestoreMount name the helper that writes a restored sealed
// volume and where it mounts the volume; the mount is the copy target, so the root stays read-only.
const (
	sealedRestorePurpose = "sealed-restore"
	sealedRestoreMount   = "/sealed"
)

var (
	// ErrSealedPassphraseRequired means a sealed volume is selected for restore but no passphrase
	// was typed and this instance holds none for the archive's key id.
	ErrSealedPassphraseRequired = errors.New("this backup holds a sealed volume; type its backup passphrase or skip sealed volumes")
	// ErrSealedPassphraseInvalid is every way a sealed volume can fail to open, which the format
	// cannot tell apart: a wrong passphrase, an altered archive or a truncated one.
	ErrSealedPassphraseInvalid = errors.New("wrong passphrase or damaged archive")
	// ErrSealedPartialRestore refuses a file-level pick inside a sealed volume; it restores whole.
	ErrSealedPartialRestore = errors.New("a sealed volume is restored whole, not file by file")
	// ErrSealedVolumeMissing means the restore target has no sealed volume at the mount; a deploy
	// rematerialises it from the vault, after which the restore can run.
	ErrSealedVolumeMissing = errors.New("the target container has no sealed volume at this mount")
	// ErrSealedTooLarge refuses a sealed volume over sealedMountMaxBytes.
	ErrSealedTooLarge = errors.New("the sealed volume is too large to back up or restore")
)

// errNoSealedKey is the internal "no active backup key" answer, which skips a sealed mount.
var errNoSealedKey = errors.New("no sealed backup key is set")

// sealedKDFSlots bounds concurrent Argon2id derivations, each of which takes 64 MiB.
var sealedKDFSlots = make(chan struct{}, 2)

// acquireKDF waits for a derivation slot; the returned func gives it back.
func acquireKDF(ctx context.Context) (func(), error) {
	select {
	case sealedKDFSlots <- struct{}{}:
		return func() { <-sealedKDFSlots }, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("waiting for a sealed key derivation slot: %w", ctx.Err())
	}
}

// sealedVolumeWriter commits a restored sealed volume's tar, whose entries sit under the mount's
// base name, into the volume behind target in run's container.
type sealedVolumeWriter func(ctx context.Context, run *BackupRun, target string, plainTar []byte) error

// SetSealedSecrets records the sealed-secrets port; nil means no backup key can exist, so sealed
// volumes are shown but cannot be included.
func (s *Service) SetSealedSecrets(p sealedsecrets.Port) {
	if p == nil {
		s.sealed.Store(nil)
		return
	}
	s.sealed.Store(&p)
}

func (s *Service) sealedSecrets() sealedsecrets.Port {
	if p := s.sealed.Load(); p != nil {
		return *p
	}
	return nil
}

// activeSealedKey returns the backup key sealed mounts are captured under, or errNoSealedKey.
// The caller clears the passphrase.
func (s *Service) activeSealedKey(ctx context.Context) (string, []byte, error) {
	port := s.sealedSecrets()
	if port == nil {
		return "", nil, errNoSealedKey
	}
	keyID, pass, err := port.ActiveBackupKey(ctx)
	if errors.Is(err, sealedsecrets.ErrNoBackupKey) || (err == nil && (keyID == "" || len(pass) == 0)) {
		clear(pass)
		return "", nil, errNoSealedKey
	}
	if err != nil {
		return "", nil, fmt.Errorf("reading the sealed backup key: %w", err)
	}
	return keyID, pass, nil
}

// sealedKeyAvailable reports whether a sealed mount can be included right now.
func (s *Service) sealedKeyAvailable(ctx context.Context) bool {
	_, pass, err := s.activeSealedKey(ctx)
	clear(pass)
	if err != nil && !errors.Is(err, errNoSealedKey) && s.logger != nil {
		s.logger.Warn("container backup: sealed backup key unavailable", "error", err)
	}
	return err == nil
}

// isSealedMount reports whether a mount point is a sealed secret volume. A mount point carries no
// labels, so the name SecretVolumeName gives the volume is what marks it.
func isSealedMount(m container.MountPoint) bool {
	return m.Type == mount.TypeVolume && coredocker.IsSecretVolumeName(m.Name)
}

// sealedMountSet returns the destinations of the container's sealed mounts.
func sealedMountSet(info container.InspectResponse) map[string]bool {
	out := map[string]bool{}
	for _, dest := range coredocker.SealedMountDestinations(info) {
		out[dest] = true
	}
	return out
}

// mountOptions lists the container's volume and bind mounts as backup options. A sealed volume is
// never selected by default, restores whole, and is disabled while no backup key is set.
func (s *Service) mountOptions(ctx context.Context, mounts []container.MountPoint) []BackupOption {
	options := []BackupOption{}
	keyChecked, keyAvailable := false, false
	for _, m := range mounts {
		if m.Destination == "" || (m.Type != mount.TypeVolume && m.Type != mount.TypeBind) {
			continue
		}
		if isSealedMount(m) {
			if !keyChecked {
				keyChecked, keyAvailable = true, s.sealedKeyAvailable(ctx)
			}
			option := BackupOption{
				Key:         "mount:" + m.Destination,
				Type:        string(m.Type),
				Label:       m.Name + " -> " + m.Destination,
				Description: "Sealed secret volume. Captured only encrypted under the backup key.",
				Sealed:      true,
			}
			if !keyAvailable {
				option.Disabled = true
				option.DisabledReason = string(sealedBackupKeyMissingCode)
			}
			options = append(options, option)
			continue
		}
		label := m.Destination
		description := "Mounted data"
		if m.Type == mount.TypeVolume && m.Name != "" {
			label = m.Name + " -> " + m.Destination
			description = "Named Docker volume mounted in the container."
		}
		if m.Type == mount.TypeBind {
			description = "Bind-mounted host path as seen through the container mount."
		}
		options = append(options, BackupOption{
			Key:         "mount:" + m.Destination,
			Type:        string(m.Type),
			Label:       label,
			Description: description,
			Default:     m.Type == mount.TypeVolume,
			Partial:     true,
		})
	}
	return options
}

// sealedCapture is the key a run seals its sealed mounts under, read once per run.
type sealedCapture struct {
	keyID string
	pass  []byte
	// mounts are the sealed mounts this run writes, in plan order; a sealed mount left out for want
	// of a key is not among them.
	mounts []string
	set    map[string]bool
}

// release clears the passphrase.
func (c *sealedCapture) release() {
	if c != nil {
		clear(c.pass)
	}
}

// prepareSealedCapture reads the backup key when the plan captures a sealed mount. Without a key
// the sealed mounts are skipped and the skip is recorded on the run: never written in plaintext.
func (s *Service) prepareSealedCapture(ctx context.Context, plan *BackupPlan, info container.InspectResponse, runID string) (*sealedCapture, error) {
	sealed := sealedMountSet(info)
	var wanted []string
	for _, mountPath := range plan.SelectedMounts {
		clean := strings.TrimSpace(mountPath)
		if sealed[clean] && selectionFor(plan.Selections, selectionKeyMountPfx+clean).captures() {
			wanted = append(wanted, clean)
		}
	}
	capture := &sealedCapture{set: sealed}
	if len(wanted) == 0 {
		return capture, nil
	}
	keyID, pass, err := s.activeSealedKey(ctx)
	if errors.Is(err, errNoSealedKey) {
		for _, dest := range wanted {
			msg := "Sealed volume " + dest + " skipped: no backup key is set."
			if s.logger != nil {
				s.logger.Warn("container backup: sealed volume skipped, no backup key", "run", runID, "mount", dest)
			}
			s.recordStageLog(ctx, runID, "mounts", msg)
		}
		return capture, nil
	}
	if err != nil {
		return nil, err
	}
	capture.keyID, capture.pass, capture.mounts = keyID, pass, wanted
	return capture, nil
}

// captures reports whether this run writes dest as a sealed archive.
func (c *sealedCapture) captures(dest string) bool {
	for _, m := range c.mounts {
		if m == dest {
			return true
		}
	}
	return false
}

// writeSealedMount copies a sealed mount out of the container and writes it as one entry sealed
// under the run's backup key. It reads the live mount, never a snapshot.
func (s *Service) writeSealedMount(ctx context.Context, cli *client.Client, tw *tar.Writer, containerID, dest, name string, capture *sealedCapture) error {
	copyCtx, cancel := context.WithTimeout(ctx, coredocker.CallTimeout)
	defer cancel()
	res, err := cli.CopyFromContainer(copyCtx, containerID, client.CopyFromContainerOptions{SourcePath: dest})
	if err != nil {
		return fmt.Errorf("copying sealed volume %s: %w", dest, err)
	}
	defer closeLogged(res.Content, "sealed volume stream")
	sealed, err := sealStream(copyCtx, capture.keyID, capture.pass, res.Content)
	if err != nil {
		return fmt.Errorf("sealing volume %s: %w", dest, err)
	}
	return writeBytes(tw, name, sealed)
}

// sealStream seals src under the key into memory, so no plaintext reaches the archive or the disk.
func sealStream(ctx context.Context, keyID string, pass []byte, src io.Reader) ([]byte, error) {
	release, err := acquireKDF(ctx)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	w, err := sealedarchive.NewWriter(&out, keyID, pass)
	release()
	if err != nil {
		return nil, err
	}
	n, err := io.Copy(w, io.LimitReader(src, sealedMountMaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("reading the volume: %w", err)
	}
	if n > sealedMountMaxBytes {
		return nil, ErrSealedTooLarge
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// restoreSealedMount opens one sealed mount entry and commits it into the volume. The typed
// passphrase wins, then the stored one for the archive's key id. The plaintext is staged in memory
// and written only after the archive read to a clean end, so a bad or cut archive writes nothing.
func (s *Service) restoreSealedMount(ctx context.Context, run *BackupRun, input RestoreBackupInput, target string, entry io.Reader) (bool, error) {
	if input.SkipSealed {
		return false, nil
	}
	h, replay, err := sealedarchive.ReadHeader(entry)
	if err != nil {
		return false, fmt.Errorf("sealed volume %s: %w: %w", target, ErrSealedPassphraseInvalid, err)
	}
	pass := []byte(input.SealedPassphrase)
	defer clear(pass)
	if len(pass) == 0 {
		stored, err := s.storedSealedPassphrase(ctx, h.KeyID)
		if err != nil {
			return false, fmt.Errorf("sealed volume %s: %w", target, err)
		}
		defer clear(stored)
		pass = stored
	}
	release, err := acquireKDF(ctx)
	if err != nil {
		return false, err
	}
	r, err := sealedarchive.NewReader(replay, pass)
	release()
	if err != nil {
		return false, fmt.Errorf("sealed volume %s: %w", target, sealedOpenError(err))
	}
	plain, err := io.ReadAll(io.LimitReader(r, sealedMountMaxBytes+1))
	defer clear(plain)
	if err != nil {
		return false, fmt.Errorf("sealed volume %s: %w", target, sealedOpenError(err))
	}
	if len(plain) > sealedMountMaxBytes {
		return false, ErrSealedTooLarge
	}
	write := s.sealedWrite
	if write == nil {
		write = s.writeSealedVolume
	}
	if err := write(ctx, run, target, plain); err != nil {
		return false, err
	}
	return true, nil
}

// storedSealedPassphrase returns this instance's passphrase for keyID, or
// ErrSealedPassphraseRequired naming the (sanitised) key the operator has to type.
func (s *Service) storedSealedPassphrase(ctx context.Context, keyID string) ([]byte, error) {
	port := s.sealedSecrets()
	if port == nil {
		return nil, fmt.Errorf("%w (key %s)", ErrSealedPassphraseRequired, sanitizeKeyID(keyID))
	}
	pass, err := port.PassphraseFor(ctx, keyID)
	if errors.Is(err, sealedsecrets.ErrNoBackupKey) || (err == nil && len(pass) == 0) {
		return nil, fmt.Errorf("%w (key %s)", ErrSealedPassphraseRequired, sanitizeKeyID(keyID))
	}
	if err != nil {
		return nil, fmt.Errorf("reading the passphrase for key %s: %w", sanitizeKeyID(keyID), err)
	}
	return pass, nil
}

// sealedOpenError maps the format's failures onto the one message an operator can act on.
func sealedOpenError(err error) error {
	if errors.Is(err, sealedarchive.ErrBadPassphrase) || errors.Is(err, sealedarchive.ErrTruncated) ||
		errors.Is(err, sealedarchive.ErrNotSealedArchive) {
		return fmt.Errorf("%w: %w", ErrSealedPassphraseInvalid, err)
	}
	return err
}

// sanitizeKeyID makes an archive's key id safe to show and log: it comes from the archive header,
// which whoever made the archive controls, so control and markup characters become '?'.
func sanitizeKeyID(id string) string {
	const maxLen = 64
	var b strings.Builder
	for i, r := range id {
		if i >= maxLen {
			b.WriteString("...")
			break
		}
		if r < 0x21 || r > 0x7e || strings.ContainsRune(`"'<>&\`+"`", r) {
			b.WriteByte('?')
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// writeSealedVolume commits a restored sealed tar into the volume mounted at target, through a
// never-started helper that mounts the volume read-write: the container mounts it read-only.
func (s *Service) writeSealedVolume(ctx context.Context, run *BackupRun, target string, plainTar []byte) error {
	cli, err := s.client(ctx, run.EnvironmentID)
	if err != nil {
		return err
	}
	volume, err := sealedVolumeAt(ctx, cli, run.ContainerID, target)
	if err != nil {
		return err
	}
	files, err := rebaseSealedTar(plainTar, path.Base(target))
	if err != nil {
		return err
	}
	defer clear(files)
	img, err := helperctr.Resolve(ctx, cli)
	if err != nil {
		return fmt.Errorf("resolving the sealed restore helper image: %w", err)
	}
	if err := s.checkSealedStorage(ctx, cli, run.EnvironmentID, img); err != nil {
		return err
	}
	spec := helperctr.Spec{Purpose: sealedRestorePurpose, Volume: volume, Target: sealedRestoreMount, Image: img}
	return helperctr.With(ctx, cli, spec, func(ctx context.Context, id string) error {
		copyCtx, cancel := context.WithTimeout(ctx, coredocker.CallTimeout)
		defer cancel()
		if _, err := cli.CopyToContainer(copyCtx, id, client.CopyToContainerOptions{DestinationPath: sealedRestoreMount, Content: bytes.NewReader(files)}); err != nil {
			return fmt.Errorf("writing sealed volume %s: %w", target, err)
		}
		return nil
	})
}

// sealedVolumeAt returns the sealed volume the container mounts at target, refusing a mount that
// is not a labelled, owned sealed volume rather than writing secrets into ordinary storage.
func sealedVolumeAt(ctx context.Context, cli *client.Client, containerID, target string) (string, error) {
	callCtx, cancel := context.WithTimeout(ctx, coredocker.CallTimeout)
	defer cancel()
	res, err := cli.ContainerInspect(callCtx, containerID, client.ContainerInspectOptions{})
	if err != nil {
		return "", fmt.Errorf("inspecting container before sealed restore: %w", err)
	}
	name := ""
	for _, m := range res.Container.Mounts {
		if m.Destination == target && isSealedMount(m) {
			name = m.Name
		}
	}
	if name == "" {
		return "", fmt.Errorf("%s: %w", target, ErrSealedVolumeMissing)
	}
	vol, err := cli.VolumeInspect(callCtx, name, client.VolumeInspectOptions{})
	if err != nil {
		return "", fmt.Errorf("inspecting sealed volume %s: %w", name, err)
	}
	if !coredocker.IsSealedVolume(vol.Volume.Labels) || vol.Volume.Labels[coredocker.SecretVolumeOwnerLabel] == "" {
		return "", fmt.Errorf("%s: %w", target, ErrSealedVolumeMissing)
	}
	return name, nil
}

// checkSealedStorage refuses a restore into an environment whose sealed root is missing, so a
// locked TPM folder is never written through to plain disk.
func (s *Service) checkSealedStorage(ctx context.Context, cli *client.Client, envID, image string) error {
	port := s.sealedSecrets()
	if port == nil {
		return nil
	}
	at, err := port.AtRest(ctx, envID)
	if err != nil {
		return fmt.Errorf("reading sealed storage of environment %s: %w", envID, err)
	}
	switch at.Mode {
	case coredocker.AtRestPlain, "":
		return nil
	case coredocker.AtRestTPM:
		return coredocker.CheckSealedRoot(ctx, cli, image, at.Root)
	default:
		return fmt.Errorf("sealed storage of environment %s: unknown mode %q", envID, at.Mode)
	}
}

// rebaseSealedTar strips the mount's base name from every entry so the tar lands at the volume
// root. Only regular files and folders inside that base are accepted; links and escapes refuse.
func rebaseSealedTar(plainTar []byte, base string) ([]byte, error) {
	var out bytes.Buffer
	tw := tar.NewWriter(&out)
	tr := tar.NewReader(bytes.NewReader(plainTar))
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("reading restored sealed volume: %w", err)
		}
		name := strings.TrimPrefix(path.Clean("/"+h.Name), "/")
		if name == base {
			continue
		}
		rel, ok := strings.CutPrefix(name, base+"/")
		if !ok || rel == "" || strings.HasPrefix(path.Clean(rel), "..") {
			return nil, fmt.Errorf("restored sealed volume entry %q is outside the volume", h.Name)
		}
		if h.Typeflag != tar.TypeReg && h.Typeflag != tar.TypeDir {
			return nil, fmt.Errorf("restored sealed volume entry %q is not a file or folder", h.Name)
		}
		h.Name = rel
		if h.Typeflag == tar.TypeDir {
			h.Name += "/"
		}
		if err := tw.WriteHeader(h); err != nil {
			return nil, fmt.Errorf("staging sealed volume: %w", err)
		}
		if _, err := io.Copy(tw, tr); err != nil {
			return nil, fmt.Errorf("staging sealed volume: %w", err)
		}
	}
	if err := tw.Close(); err != nil {
		return nil, fmt.Errorf("staging sealed volume: %w", err)
	}
	return out.Bytes(), nil
}

// sealedManifest is the part of an archive manifest that lists its sealed mounts.
type sealedManifest struct {
	SealedMounts []string `json:"sealedMounts"`
}

// archiveHasSealedMounts reports whether a backup holds a sealed mount, from its manifest (the
// first entry). The agent restore cannot open one, so any doubt answers true.
func (s *Service) archiveHasSealedMounts(ctx context.Context, run *BackupRun, secretKey string) bool {
	file, decrypted, err := s.openRestoreArchive(ctx, run, secretKey)
	if err != nil {
		return true
	}
	defer closeLogged(file, "backup archive")
	defer closeLogged(decrypted, "decrypted backup stream")
	tr := tar.NewReader(decrypted)
	h, err := tr.Next()
	if err != nil || h.Name != "manifest.json" {
		return true
	}
	var manifest sealedManifest
	if err := json.NewDecoder(tr).Decode(&manifest); err != nil {
		return true
	}
	return len(manifest.SealedMounts) > 0
}

// planCapturesSealedMount reports whether a plan selects one of its container's sealed mounts. The
// agent ignores selections and only the host seals, so any doubt answers true.
func (s *Service) planCapturesSealedMount(ctx context.Context, plan *BackupPlan) bool {
	cli, err := s.client(ctx, plan.EnvironmentID)
	if err != nil {
		return true
	}
	callCtx, cancel := context.WithTimeout(ctx, coredocker.CallTimeout)
	defer cancel()
	res, err := cli.ContainerInspect(callCtx, plan.ContainerID, client.ContainerInspectOptions{})
	if err != nil {
		return true
	}
	sealed := sealedMountSet(res.Container)
	for _, mountPath := range plan.SelectedMounts {
		clean := strings.TrimSpace(mountPath)
		if sealed[clean] {
			return true
		}
	}
	return false
}

// annotateSealedKeys tells the restore dialog which sealed rows this instance can open on its own
// and which need the passphrase typed; the passphrase itself is cleared at once.
func (s *Service) annotateSealedKeys(ctx context.Context, items []BackupOption) {
	port := s.sealedSecrets()
	if port == nil {
		return
	}
	for i := range items {
		if !items[i].Sealed || items[i].rawKeyID == "" {
			continue
		}
		pass, err := port.PassphraseFor(ctx, items[i].rawKeyID)
		items[i].KeyStored = err == nil && len(pass) > 0
		clear(pass)
	}
}
