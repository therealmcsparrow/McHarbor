// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import type { PermissionSelection } from '@resources/components/security/PermissionEditor';
import { scopesFromSelection, selectionFromScopes } from './useAPIKeyForm';
import {
  ISSUER_PRESETS,
  type ClaimRule,
  type IssuerPreset,
  type WorkloadPolicy,
  type WorkloadPolicyInput,
} from './useWorkloadPolicies';

/** A claim rule as edited, with a stable row id so typing never remounts its inputs. */
export type RuleRow = ClaimRule & { rowId: string };

let nextRowId = 0;
export function ruleRow(rule: ClaimRule): RuleRow {
  nextRowId += 1;
  return { ...rule, rowId: `rule-${nextRowId}` };
}

export type WorkloadPolicyFormState = {
  name: string;
  description: string;
  issuerPreset: IssuerPreset;
  issuer: string;
  audience: string;
  claimRules: RuleRow[];
  roleIds: string[];
  environmentIds: string[];
  selection: PermissionSelection;
  ttlMinutes: number;
  maxTokenAgeMinutes: number;
  enabled: boolean;
};

/** The claim each preset is usually pinned on, offered as the first rule of a new policy. */
const FIRST_RULE: Record<IssuerPreset, ClaimRule> = {
  github: { claim: 'repository', pattern: '' },
  gitlab: { claim: 'project_path', pattern: '' },
  custom: { claim: 'sub', pattern: '' },
};

function emptyState(): WorkloadPolicyFormState {
  return {
    name: '',
    description: '',
    issuerPreset: 'github',
    issuer: ISSUER_PRESETS.github,
    audience: '',
    claimRules: [ruleRow(FIRST_RULE.github)],
    roleIds: [],
    environmentIds: [],
    selection: { overrides: {}, wildcard: false },
    ttlMinutes: 15,
    maxTokenAgeMinutes: 60,
    enabled: true,
  };
}

function stateFromPolicy(policy: WorkloadPolicy | null): WorkloadPolicyFormState {
  if (!policy) return emptyState();
  return {
    name: policy.name,
    description: policy.description,
    issuerPreset: policy.issuerPreset,
    issuer: policy.issuer,
    audience: policy.audience,
    claimRules: policy.claimRules.map(ruleRow),
    roleIds: [...policy.roleIds],
    environmentIds: [...policy.environmentIds],
    selection: selectionFromScopes(policy.scopes),
    ttlMinutes: policy.ttlMinutes,
    maxTokenAgeMinutes: policy.maxTokenAgeMinutes,
    enabled: policy.enabled,
  };
}

/** Form state for the trust policy dialog, reseeded whenever the dialog opens. */
export function useWorkloadPolicyForm(existing: WorkloadPolicy | null, isOpen: boolean) {
  const [state, setState] = useState<WorkloadPolicyFormState>(() => stateFromPolicy(existing));
  const [seeded, setSeeded] = useState({ isOpen, existing });
  if (seeded.isOpen !== isOpen || seeded.existing !== existing) {
    setSeeded({ isOpen, existing });
    if (isOpen) setState(stateFromPolicy(existing));
  }

  const set = <K extends keyof WorkloadPolicyFormState>(key: K, value: WorkloadPolicyFormState[K]) =>
    setState((prev) => ({ ...prev, [key]: value }));

  // Switching preset swaps the issuer only while it still holds a preset's default, so a
  // self-managed GitLab URL the operator typed is never thrown away.
  const setPreset = (preset: IssuerPreset) =>
    setState((prev) => {
      const presetDefaults = Object.values(ISSUER_PRESETS);
      const issuer =
        prev.issuer === '' || presetDefaults.includes(prev.issuer)
          ? preset === 'custom'
            ? ''
            : ISSUER_PRESETS[preset]
          : prev.issuer;
      const untouchedRules = prev.claimRules.every((rule) => rule.pattern.trim() === '');
      return {
        ...prev,
        issuerPreset: preset,
        issuer,
        claimRules: untouchedRules ? [ruleRow(FIRST_RULE[preset])] : prev.claimRules,
      };
    });

  const rules = state.claimRules
    .map((rule) => ({ claim: rule.claim.trim(), pattern: rule.pattern.trim() }))
    .filter((rule) => rule.claim !== '' || rule.pattern !== '');
  const rulesComplete = rules.length > 0 && rules.every((rule) => rule.claim !== '' && rule.pattern !== '');
  const ttlValid = Number.isInteger(state.ttlMinutes) && state.ttlMinutes >= 1 && state.ttlMinutes <= 60;
  const maxAgeValid =
    Number.isInteger(state.maxTokenAgeMinutes) && state.maxTokenAgeMinutes >= 1 && state.maxTokenAgeMinutes <= 360;
  const valid =
    state.name.trim() !== '' &&
    state.issuer.trim() !== '' &&
    rulesComplete &&
    state.roleIds.length > 0 &&
    ttlValid &&
    maxAgeValid;

  const body: WorkloadPolicyInput = {
    name: state.name.trim(),
    description: state.description.trim(),
    issuerPreset: state.issuerPreset,
    issuer: state.issuer.trim(),
    audience: state.audience.trim(),
    claimRules: rules,
    roleIds: state.roleIds,
    scopes: scopesFromSelection(state.selection),
    environmentIds: state.environmentIds,
    ttlMinutes: state.ttlMinutes,
    maxTokenAgeMinutes: state.maxTokenAgeMinutes,
    enabled: state.enabled,
  };

  return { state, set, setPreset, valid, rulesComplete, body };
}
