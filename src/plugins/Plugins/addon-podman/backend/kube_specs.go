// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// reasonPodSpecUnknown is the reason key the host move sheet labels for a pod this plugin did
// not create from kube YAML it still holds: replaying `generate kube` output would silently
// drop settings YAML cannot express.
const reasonPodSpecUnknown = "pod_spec_unknown"

// kubeSpec is the exact YAML a pod was created from, tied to the pod it created by id so a
// pod that was removed and recreated by other means no longer matches.
type kubeSpec struct {
	PodID string
	YAML  string
}

// kubeSpecStore keeps kubeSpec rows per environment and pod name.
type kubeSpecStore interface {
	Get(ctx context.Context, envID, pod string) (kubeSpec, bool, error)
	Put(ctx context.Context, envID, pod, podID, yaml string) error
	Delete(ctx context.Context, envID, pod string) error
	List(ctx context.Context, envID string) ([]specRef, error)
}

// specRef names a stored spec without its YAML, so a sweep never decrypts anything.
type specRef struct {
	Pod     string
	PodID   string
	Created time.Time
}

// specSweepGrace keeps a spec the sweep would otherwise judge gone: a list taken just before a
// play finished does not show the new pod yet, and its row must survive that race.
var specSweepGrace = time.Minute

// errSpecUndecryptable marks a stored spec the host cipher could not open; callers treat the pod
// as unknown rather than failing.
var errSpecUndecryptable = errors.New("kube spec could not be decrypted")

// errNoSpecEncryption is returned by Put when the host gave the plugin no encryption handle: the
// YAML may carry env values and Secret objects, so it is never written in plain text.
var errNoSpecEncryption = errors.New("no encryption handle: kube spec not stored")

type sqlKubeSpecs struct {
	db  plugin.DBHandle
	enc plugin.EncryptionHandle
}

// newKubeSpecStore stores specs in the plugin's own table, encrypted through the host's
// EncryptionHandle because the YAML can hold secrets.
func newKubeSpecStore(db plugin.DBHandle, enc plugin.EncryptionHandle) kubeSpecStore {
	return sqlKubeSpecs{db: db, enc: enc}
}

func (s sqlKubeSpecs) Get(ctx context.Context, envID, pod string) (kubeSpec, bool, error) {
	rows, err := s.db.Query(ctx, `SELECT pod_id, yaml_enc FROM plugin_addon_podman_kube_specs
		WHERE environment_id = ? AND pod_name = ? LIMIT 1`, envID, pod)
	if err != nil {
		return kubeSpec{}, false, fmt.Errorf("reading the kube spec of %s: %w", pod, err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		return kubeSpec{}, false, rows.Err()
	}
	var out kubeSpec
	var cipher string
	if err := rows.Scan(&out.PodID, &cipher); err != nil {
		return kubeSpec{}, false, fmt.Errorf("reading the kube spec of %s: %w", pod, err)
	}
	if s.enc == nil {
		return kubeSpec{}, false, fmt.Errorf("%w: %s", errSpecUndecryptable, pod)
	}
	plain, err := s.enc.DecryptString(cipher)
	if err != nil {
		return kubeSpec{}, false, fmt.Errorf("%w: %s: %v", errSpecUndecryptable, pod, err)
	}
	out.YAML = plain
	return out, true, nil
}

func (s sqlKubeSpecs) Put(ctx context.Context, envID, pod, podID, text string) error {
	if s.enc == nil {
		return errNoSpecEncryption
	}
	cipher, err := s.enc.EncryptString(text)
	if err != nil {
		return fmt.Errorf("encrypting the kube spec of %s: %w", pod, err)
	}
	_, err = s.db.Exec(ctx, `INSERT INTO plugin_addon_podman_kube_specs
		(environment_id, pod_name, pod_id, yaml_enc, created_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(environment_id, pod_name) DO UPDATE SET
		pod_id = excluded.pod_id, yaml_enc = excluded.yaml_enc, created_at = excluded.created_at`,
		envID, pod, podID, cipher, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return fmt.Errorf("storing the kube spec of %s: %w", pod, err)
	}
	return nil
}

func (s sqlKubeSpecs) Delete(ctx context.Context, envID, pod string) error {
	_, err := s.db.Exec(ctx, `DELETE FROM plugin_addon_podman_kube_specs
		WHERE environment_id = ? AND pod_name = ?`, envID, pod)
	if err != nil {
		return fmt.Errorf("dropping the kube spec of %s: %w", pod, err)
	}
	return nil
}

func (s sqlKubeSpecs) List(ctx context.Context, envID string) ([]specRef, error) {
	rows, err := s.db.Query(ctx, `SELECT pod_name, pod_id, created_at FROM plugin_addon_podman_kube_specs
		WHERE environment_id = ? LIMIT 1000`, envID)
	if err != nil {
		return nil, fmt.Errorf("listing kube specs: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []specRef
	for rows.Next() {
		var r specRef
		var created string
		if err := rows.Scan(&r.Pod, &r.PodID, &created); err != nil {
			return nil, fmt.Errorf("listing kube specs: %w", err)
		}
		r.Created, _ = time.Parse(time.RFC3339, created)
		out = append(out, r)
	}
	return out, rows.Err()
}

// sweepSpecs drops the rows of pods that no longer exist, or exist under another id, so an
// encrypted spec never outlives the pod it was recorded for. Failures only log: the next list retries.
func (s *Service) sweepSpecs(ctx context.Context, envID string, pods []Pod) {
	if s.specs == nil {
		return
	}
	refs, err := s.specs.List(ctx, envID)
	if err != nil {
		s.warnSpec("sweep", envID, "", err)
		return
	}
	live := make(map[string]string, len(pods))
	for _, p := range pods {
		live[p.Name] = p.ID
	}
	for _, r := range refs {
		if id, ok := live[r.Pod]; ok && id == r.PodID {
			continue
		}
		if time.Since(r.Created) < specSweepGrace {
			continue
		}
		if err := s.specs.Delete(ctx, envID, r.Pod); err != nil {
			s.warnSpec("sweep", envID, r.Pod, err)
		}
	}
}

// dropSpec removes the row of pod name once the pod is gone.
func (s *Service) dropSpec(ctx context.Context, envID, name string) {
	if s.specs == nil || name == "" {
		return
	}
	if err := s.specs.Delete(ctx, envID, name); err != nil {
		s.warnSpec("delete", envID, name, err)
	}
}

func (s *Service) warnSpec(op, envID, pod string, err error) {
	if s.log != nil {
		s.log.Warn("podman: kube spec cleanup failed", "op", op, "env", envID, "pod", pod, "error", err)
	}
}

// singlePodName returns the one pod a kube document set creates (a Pod, or a Deployment's
// "<name>-pod"), or "" when it creates none or several: replaying a multi-pod file for one
// pod would replace the others too.
func singlePodName(text string) string {
	docs, err := parseKubeDocs(text)
	if err != nil {
		return ""
	}
	name := ""
	for _, d := range docs {
		root := resolve(d)
		if root != nil && root.Kind == yaml.DocumentNode && len(root.Content) > 0 {
			root = resolve(root.Content[0])
		}
		kind, _ := field(root, "kind")
		if kind == nil {
			continue
		}
		var suffix string
		switch strings.ToLower(kind.Value) {
		case "pod":
		case "deployment":
			suffix = "-pod"
		case "persistentvolumeclaim", "configmap", "secret":
			continue
		default:
			return ""
		}
		meta, _ := field(root, "metadata")
		n, _ := field(meta, "name")
		if n == nil || n.Value == "" || name != "" {
			return ""
		}
		name = n.Value + suffix
	}
	return name
}

// recordKubeSpec keeps text as the spec of the pod a successful play just created. A play
// that did not create exactly one pod keeps nothing, so those pods stay unknown.
func (s *Service) recordKubeSpec(ctx context.Context, envID, text string, rep *KubeReport) {
	if s.specs == nil || rep == nil || len(rep.Errors) > 0 || len(rep.Pods) != 1 {
		return
	}
	name := singlePodName(text)
	if name == "" {
		return
	}
	// The pod exists either way; a spec that could not be stored only leaves it unknown to a
	// later move, which refuses it instead of replaying lossy YAML.
	if err := s.specs.Put(ctx, envID, name, rep.Pods[0], text); err != nil && s.log != nil {
		s.log.Warn("podman: kube spec not stored, pod stays unknown", "env", envID, "pod", name, "error", err)
	}
}

// podSpec returns the stored YAML of pod name when it was recorded for the pod that runs now.
func (s *Service) podSpec(ctx context.Context, envID, name, podID string) (string, bool, error) {
	if s.specs == nil || podID == "" {
		return "", false, nil
	}
	spec, ok, err := s.specs.Get(ctx, envID, name)
	if errors.Is(err, errSpecUndecryptable) {
		if s.log != nil {
			s.log.Error("podman: stored kube spec unreadable, pod treated as unknown", "env", envID, "pod", name, "error", err)
		}
		return "", false, nil
	}
	if err != nil || !ok || spec.PodID != podID {
		return "", false, err
	}
	return spec.YAML, true, nil
}

// podIDOf looks up the id of the pod called name.
func (s *Service) podIDOf(ctx context.Context, envID, name string) (string, error) {
	pods, err := s.Pods(ctx, envID)
	if err != nil {
		return "", err
	}
	for _, p := range pods {
		if p.Name == name {
			return p.ID, nil
		}
	}
	return "", ErrPodNotFound
}
