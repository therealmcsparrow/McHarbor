// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"net/url"
	"sort"
	"time"
)

// srcSealedVolumes is the per-environment count of sealed secret volumes and where each environment
// keeps them. It reads volume flags and storage metadata only; a sealed file is never read.
const srcSealedVolumes = "sealed_volumes"

// sealedEnvCap bounds how many environments one report reads for sealed storage.
const sealedEnvCap = 50

// govSealedRow is one environment's sealed secret storage: how many sealed volumes it holds and the
// at-rest mode they are kept in. Mode is empty when the caller may not read it.
type govSealedRow struct {
	EnvironmentID   string `json:"environmentId"`
	Environment     string `json:"environment"`
	SealedVolumes   int    `json:"sealedVolumes"`
	Mode            string `json:"mode"`
	TPMSupported    bool   `json:"tpmSupported"`
	StorageReadable bool   `json:"-"`
}

// govCollectSealed reads every environment's volumes for the sealed flag and its sealed-storage
// mode. The volume read decides whether the row exists; a refused storage read leaves the mode unknown
// instead of failing the section, because the mode needs a global permission the volume list does not.
func govCollectSealed(ctx context.Context, api *hostAPI, g *governanceData) {
	started := time.Now()
	const label = "Sealed secret volumes"
	type env struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	envs := []env{{ID: api.envID}}
	if api.envID == "" {
		if ok, note := api.doGet(ctx, "/api/environments", nil, &envs); !ok {
			api.record(srcSealedVolumes, label, false, note, started)
			return
		}
		if len(envs) > sealedEnvCap {
			envs = envs[:sealedEnvCap]
		}
	}
	rows := make([]govSealedRow, len(envs))
	notes := make([]string, len(envs))
	fanOut(len(envs), func(i int) {
		var vols []struct {
			Sealed bool `json:"sealed"`
		}
		ok, note := api.doGet(ctx, "/api/volumes", map[string]string{"env": envs[i].ID}, &vols)
		if !ok {
			notes[i] = note
			return
		}
		row := govSealedRow{EnvironmentID: envs[i].ID, Environment: envs[i].Name}
		if row.Environment == "" {
			row.Environment = envs[i].ID
		}
		for _, v := range vols {
			if v.Sealed {
				row.SealedVolumes++
			}
		}
		var state struct {
			Mode         string `json:"mode"`
			TPMSupported bool   `json:"tpmSupported"`
		}
		if ok, _ := api.doGet(ctx, "/api/secrets/sealed-storage/"+url.PathEscape(envs[i].ID), nil, &state); ok {
			row.Mode, row.TPMSupported, row.StorageReadable = state.Mode, state.TPMSupported, true
		}
		rows[i] = row
	})
	g.Sealed = nil
	failed := ""
	for i, r := range rows {
		if notes[i] != "" {
			if failed == "" {
				failed = notes[i]
			}
			continue
		}
		g.Sealed = append(g.Sealed, r)
	}
	if len(g.Sealed) == 0 && failed != "" {
		api.record(srcSealedVolumes, label, false, failed, started)
		return
	}
	api.record(srcSealedVolumes, label, true, "", started)
}

// sealedSourceCatalog is the ad-hoc menu entry for sealed secret storage.
func sealedSourceCatalog() []sourceDescriptor {
	return []sourceDescriptor{
		{srcSealedVolumes, "Sealed secret volumes per environment and the at-rest mode they are kept in (plain or TPM-protected folder). Counts and modes only, never a file name or content",
			[]string{"environment", "sealed_volumes", "mode"}},
	}
}

// projectSealed is projectSource's case for the sealed storage rows; nil for any other key.
func projectSealed(snap *Snapshot, key string, cap int) any {
	if key != srcSealedVolumes {
		return nil
	}
	out := make([]map[string]any, 0, cap)
	for i, r := range snap.Governance.Sealed {
		if i >= cap {
			break
		}
		out = append(out, map[string]any{"environment": r.Environment, "sealed_volumes": r.SealedVolumes, "mode": r.Mode})
	}
	return out
}

// sealedModeLabel names an at-rest mode for a reader; an unreadable mode is not shown as plain.
func sealedModeLabel(r govSealedRow) (string, Status) {
	switch {
	case !r.StorageReadable:
		return "Not readable", StatusMuted
	case r.Mode == "tpm":
		return "TPM-protected folder", StatusGood
	}
	return "Plain volumes", StatusMuted
}

// sealedSection is the secrets-hygiene report's "Sealed secret volumes" section: per environment, how
// many sealed volumes it holds and the at-rest mode they are kept in.
func sealedSection(snap *Snapshot) Section {
	s := section(Operational, "Sealed volumes per environment")
	if !snap.available(srcSealedVolumes) {
		return withBlocks(s, govNotAssessed(snap, srcSealedVolumes, "Sealed secret storage"))
	}
	rows := append([]govSealedRow(nil), snap.Governance.Sealed...)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Environment < rows[j].Environment })
	total := 0
	for _, r := range rows {
		total += r.SealedVolumes
	}
	s = withBlocks(s, para("Secrets delivered as files live in sealed volumes: readable only by root, left out of file listings and "+
		"container backups unless a sealed backup passphrase is set. The at-rest mode says whether the files sit on plain "+
		"Docker volumes or in a folder unlocked by the host's TPM. Counts and modes only; no file name or content is read."),
		kpis(KPI{Label: "Sealed volumes", Value: fmtInt(total)}, KPI{Label: "Environments", Value: fmtInt(len(rows))}))
	if len(rows) == 0 {
		return withBlocks(s, callout(StatusMuted, "No environments", "No environment could be read."))
	}
	cells := make([][]Cell, 0, len(rows))
	for _, r := range rows {
		label, tone := sealedModeLabel(r)
		cells = append(cells, []Cell{cell(r.Environment), cell(fmtInt(r.SealedVolumes)), pill(label, tone)})
	}
	return withBlocks(s, table([]Column{
		{Label: "Environment", Width: 2.2},
		{Label: "Sealed volumes", Width: 1.2, Align: "right"},
		{Label: "At-rest mode", Width: 1.8},
	}, cells, "Sealed volumes per environment", "The mode is read with secrets.sealed_storage.manage; without it the mode shows as not readable."))
}
