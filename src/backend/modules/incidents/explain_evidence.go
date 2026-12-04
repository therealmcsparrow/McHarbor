// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package incidents

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/moby/moby/client"

	explainc "github.com/therealmcsparrow/mcharbor/core/contracts/explain"
	"github.com/therealmcsparrow/mcharbor/core/docker"
)

// containerEvidence reuses the incident assembler, so Explain sees exactly what the narrator sees.
type containerEvidence struct {
	db   *sql.DB
	pool *docker.ClientPool
}

// NewExplainEvidence returns the evidence source for container explanations.
func NewExplainEvidence(db *sql.DB, pool *docker.ClientPool) explainc.EvidenceSource {
	return containerEvidence{db: db, pool: pool}
}

// Gather inspects the container, joins its open incident when one exists, and renders the
// assembler's already-redacted bundle into citable blocks.
func (e containerEvidence) Gather(ctx context.Context, kind, envID, id string) (*explainc.Bundle, error) {
	if kind != explainc.KindContainer {
		return nil, explainc.ErrUnsupportedKind
	}
	if e.pool == nil {
		return nil, explainc.ErrSubjectNotFound
	}
	cli, err := e.pool.GetContext(ctx, envID)
	if err != nil {
		return nil, fmt.Errorf("docker client: %w", err)
	}
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	info, err := cli.ContainerInspect(cctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", explainc.ErrSubjectNotFound, err)
	}
	name := strings.TrimPrefix(info.Container.Name, "/")
	in := &Incident{
		EnvID: envID, SubjectType: "container", SubjectName: name,
		FirstSignalAt: time.Now().UTC().Format(time.RFC3339),
	}
	bundle := &explainc.Bundle{Name: name}
	var open *Incident
	if o, oerr := NewStore(e.db).OpenFor(cctx, envID, name); oerr == nil && o != nil {
		open = o
		in.FirstSignalAt = o.FirstSignalAt
		in.StackName = o.StackName
		bundle.IncidentID = o.ID
	}
	asm := &Assembler{DB: e.db, Now: time.Now, ReaderFor: func(env string) (DockerReader, error) { return e.pool.GetContext(cctx, env) }}
	ev, err := asm.Assemble(cctx, in)
	if err != nil {
		return nil, fmt.Errorf("assembling evidence: %w", err)
	}
	bundle.Items = evidenceItems(ev, open)
	return bundle, nil
}

func jsonLines[T any](rows []T) string {
	var b strings.Builder
	for _, r := range rows {
		raw, err := json.Marshal(r)
		if err != nil {
			continue
		}
		b.Write(raw)
		b.WriteByte('\n')
	}
	return b.String()
}

func evidenceItems(ev *Evidence, open *Incident) []explainc.EvidenceItem {
	var items []explainc.EvidenceItem
	add := func(id, label, text string) {
		if strings.TrimSpace(text) != "" {
			items = append(items, explainc.EvidenceItem{ID: id, Label: label, Text: text})
		}
	}
	if raw, err := json.Marshal(ev.Container); err == nil {
		add("state", "Container state, exit code, restarts, OOM, health", string(raw))
	}
	add("logs", "Recent log lines", strings.Join(ev.Logs, "\n")+noteLine(ev.LogsNote))
	add("events", "Recent lifecycle events", jsonLines(ev.Events))
	add("image_changes", "Image changes", jsonLines(ev.ImageChanges))
	add("audit", "Recent changes by operators", jsonLines(ev.Audit))
	add("alerts", "Alerts", jsonLines(ev.Alerts))
	add("deploys", "Recent deployments", jsonLines(ev.Deploys))
	add("drift", "Configuration drift", jsonLines(ev.Drift))
	if open != nil {
		text := fmt.Sprintf("signal=%s count=%d first=%s", open.Signal, open.SignalCount, open.FirstSignalAt)
		if open.Narrative != nil {
			text += "\nearlier narrative: " + open.Narrative.Summary
		}
		add("incident", "Open incident for this container", text)
	}
	return items
}

func noteLine(note string) string {
	if note == "" {
		return ""
	}
	return "\n[logs note: " + note + "]"
}
