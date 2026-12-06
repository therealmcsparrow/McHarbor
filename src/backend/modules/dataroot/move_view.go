// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

// MoveItemView is one workload of a move as the progress and Storage cleanup lists read it. Times
// are RFC 3339 UTC or empty; errorCode is a reason key (or the agent's errorCode) and
// errorMessage its translation, errorDetail the redacted cause.
type MoveItemView struct {
	ID             string `json:"id"`
	MoveID         string `json:"moveId"`
	Seq            int    `json:"seq"`
	Kind           string `json:"kind"`
	Ref            string `json:"ref"`
	Name           string `json:"name"`
	OldPath        string `json:"oldPath"`
	NewPath        string `json:"newPath"`
	Bytes          int64  `json:"bytes"`
	Phase          string `json:"phase"`
	HealthUntil    string `json:"healthUntil"`
	DeleteAfter    string `json:"deleteAfter"`
	HasBackupPlan  bool   `json:"hasBackupPlan"`
	BackupRunID    string `json:"backupRunId"`
	ManifestSHA256 string `json:"manifestSha256"`
	ErrorCode      string `json:"errorCode"`
	ErrorMessage   string `json:"errorMessage"`
	ErrorDetail    string `json:"errorDetail"`
	// Stripped lists the files the copy took a file capability or a setuid/setgid bit from, and
	// CopyWarnings what else it warned about; both are empty lists when there was nothing.
	Stripped     []string `json:"stripped"`
	CopyWarnings []Check  `json:"copyWarnings"`
	// Delegate is the last status a delegate plugin reported for its item, nil for any other item.
	Delegate *DelegateStatus `json:"delegate,omitempty"`
	// LabelNS and LabelKey name a plugin item's kind in the plugin's own i18n namespace.
	LabelNS   string `json:"labelNs,omitempty"`
	LabelKey  string `json:"labelKey,omitempty"`
	UpdatedAt string `json:"updatedAt"`
}

// MoveView is one move with its items in tick order.
type MoveView struct {
	ID            string `json:"id"`
	EnvironmentID string `json:"environmentId"`
	FromRoot      string `json:"fromRoot"`
	ToRoot        string `json:"toRoot"`
	State         string `json:"state"`
	GraceHours    int    `json:"graceHours"`
	RequestedBy   string `json:"requestedBy"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`
	FinishedAt    string `json:"finishedAt"`
	// PausedReason is requester_inactive while an open move waits because its requester is gone,
	// and PausedMessage its translation; both empty otherwise.
	PausedReason  string         `json:"pausedReason,omitempty"`
	PausedMessage string         `json:"pausedMessage,omitempty"`
	Items         []MoveItemView `json:"items"`
}

// MovePausedRequesterInactive is MoveView.PausedReason for a move whose requester is gone.
const MovePausedRequesterInactive = "requester_inactive"

// paused fills v's pause from a live check of the requester; a check that cannot run shows no
// pause, because the move itself is only retried then.
func (s *Service) paused(ctx context.Context, m Move, v *MoveView, lang i18n.Lang) {
	if m.State != MoveRunning && m.State != MoveWaiting {
		return
	}
	if errors.Is(s.requesterActive(ctx, m), errRequesterInactive) {
		v.PausedReason = MovePausedRequesterInactive
		v.PausedMessage = i18n.T(lang, ErrDataRootRequesterInactive)
	}
}

// View renders it for lang.
func (it MoveItem) View(lang i18n.Lang) MoveItemView {
	v := MoveItemView{
		ID: it.ID, MoveID: it.MoveID, Seq: it.Seq, Kind: it.Kind, Ref: it.Ref, Name: it.Name,
		OldPath: it.OldPath, NewPath: it.NewPath, Bytes: it.Bytes, Phase: it.Phase,
		HealthUntil: it.HealthUntil, DeleteAfter: it.DeleteAfter,
		HasBackupPlan: it.BackupPlanIDs != "" && it.BackupPlanIDs != BackupPlansUnknown,
		BackupRunID:   it.BackupRunID, ManifestSHA256: it.ManifestSHA256,
		ErrorCode: it.ErrorCode, ErrorDetail: it.ErrorDetail, UpdatedAt: it.UpdatedAt,
		LabelNS: it.LabelNS, LabelKey: it.LabelKey,
	}
	v.Stripped, v.CopyWarnings = it.copyNotes()
	v.Delegate = it.delegateStatus()
	if it.ErrorCode != "" {
		v.ErrorMessage = i18n.T(lang, ItemReasonMessage(it.ErrorCode))
	}
	return v
}

// copyNotes are what the copy reported stripping and warning about; a note that cannot be read
// shows as none rather than failing the whole view.
func (it MoveItem) copyNotes() ([]string, []Check) {
	n := copyNotes{Stripped: []string{}, Warnings: []Check{}}
	if it.CopyNotes != "" && json.Unmarshal([]byte(it.CopyNotes), &n) != nil {
		return []string{}, []Check{}
	}
	if n.Stripped == nil {
		n.Stripped = []string{}
	}
	if n.Warnings == nil {
		n.Warnings = []Check{}
	}
	return n.Stripped, n.Warnings
}

// copyNotes is the JSON kept in data_root_move_items.copy_notes; a delegate plugin's item keeps its
// last status there instead, since nothing is copied for it.
type copyNotes struct {
	Stripped []string        `json:"stripped,omitempty"`
	Warnings []Check         `json:"warnings,omitempty"`
	Delegate *DelegateStatus `json:"delegate,omitempty"`
}

// delegateStatus is the status a delegate plugin last reported for it, nil when there is none.
func (it MoveItem) delegateStatus() *DelegateStatus {
	var n copyNotes
	if it.CopyNotes == "" || json.Unmarshal([]byte(it.CopyNotes), &n) != nil {
		return nil
	}
	return n.Delegate
}

// notesOf encodes what a copy reported, "" when it reported nothing.
func notesOf(cp CopyResult) string {
	if len(cp.Stripped) == 0 && len(cp.Warnings) == 0 {
		return ""
	}
	raw, err := json.Marshal(copyNotes{Stripped: cp.Stripped, Warnings: cp.Warnings})
	if err != nil {
		return ""
	}
	return string(raw)
}

func viewOf(m Move, items []MoveItem, lang i18n.Lang) MoveView {
	v := MoveView{
		ID: m.ID, EnvironmentID: m.EnvironmentID, FromRoot: m.FromRoot, ToRoot: m.ToRoot, State: m.State,
		GraceHours: m.GraceHours, RequestedBy: m.RequestedBy, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
		FinishedAt: m.FinishedAt, Items: make([]MoveItemView, 0, len(items)),
	}
	for _, it := range items {
		v.Items = append(v.Items, it.View(lang))
	}
	return v
}

// Moves returns one page of envID's moves, newest first, each with its items, and the total.
func (s *Service) Moves(ctx context.Context, envID string, page, perPage int, lang i18n.Lang) ([]MoveView, int, error) {
	if _, err := s.env(ctx, envID); err != nil {
		return nil, 0, err
	}
	ms, total, err := s.moves.ListMoves(ctx, envID, page, perPage)
	if err != nil {
		return nil, 0, err
	}
	out := make([]MoveView, 0, len(ms))
	for _, m := range ms {
		items, err := s.moves.Items(ctx, m.ID)
		if err != nil {
			return nil, 0, err
		}
		v := viewOf(m, items, lang)
		s.paused(ctx, m, &v, lang)
		out = append(out, v)
	}
	return out, total, nil
}

// MoveDetail returns one move of envID with its items; a move of another environment is not found.
func (s *Service) MoveDetail(ctx context.Context, envID, moveID string, lang i18n.Lang) (MoveView, error) {
	m, err := s.moves.Move(ctx, moveID)
	if errors.Is(err, ErrMoveNotFound) || (err == nil && m.EnvironmentID != envID) {
		return MoveView{}, refuse(http.StatusNotFound, ErrDataRootMoveNotFound, nil)
	}
	if err != nil {
		return MoveView{}, err
	}
	items, err := s.moves.Items(ctx, moveID)
	if err != nil {
		return MoveView{}, err
	}
	v := viewOf(m, items, lang)
	s.paused(ctx, m, &v, lang)
	return v, nil
}

// OldCopies returns one page of envID's items that still hold an old copy, every move included,
// failed items among them, newest move first, and the total.
func (s *Service) OldCopies(ctx context.Context, envID string, page, perPage int, lang i18n.Lang) ([]MoveItemView, int, error) {
	if _, err := s.env(ctx, envID); err != nil {
		return nil, 0, err
	}
	items, total, err := s.moves.OldCopies(ctx, envID, page, perPage)
	if err != nil {
		return nil, 0, err
	}
	out := make([]MoveItemView, 0, len(items))
	for _, it := range items {
		out = append(out, it.View(lang))
	}
	return out, total, nil
}
