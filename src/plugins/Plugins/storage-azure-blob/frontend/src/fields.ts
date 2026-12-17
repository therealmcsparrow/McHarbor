// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

export type AuthMethod = 'account_key' | 'sas_token' | 'entra_id';

export const AUTH_METHODS: readonly AuthMethod[] = ['account_key', 'sas_token', 'entra_id'];

export type FieldDescriptor = {
  // key is the name the field has in the host's form value. tenantId, clientId and clientSecret are
  // the host's typed storage columns (the host maps them to tenant_id, client_id and client_secret
  // for the backend, and clientSecret can be linked to a vault secret). Every other key, including
  // endpoint_url, travels in the per-row config under the same name. The override must not use the
  // typed endpoint column: the host's backup upload does not copy it into the plugin config.
  key: string;
  // i18nKey is the segment under config.field.<i18nKey>.* in the plugin's bundle.
  i18nKey: string;
  type: 'text' | 'secret';
  visible?: (auth: AuthMethod) => boolean;
  required?: boolean;
};

// FIELDS is the render order. It mirrors azureConfigSchema in backend/main.go.
export const FIELDS: readonly FieldDescriptor[] = [
  { key: 'account_name', i18nKey: 'account_name', type: 'text', required: true },
  { key: 'container', i18nKey: 'container', type: 'text', required: true },
  { key: 'prefix', i18nKey: 'prefix', type: 'text' },
  { key: 'account_key', i18nKey: 'account_key', type: 'secret', visible: (a) => a === 'account_key' },
  { key: 'sas_token', i18nKey: 'sas_token', type: 'secret', visible: (a) => a === 'sas_token' },
  { key: 'tenantId', i18nKey: 'tenant_id', type: 'text', visible: (a) => a === 'entra_id' },
  { key: 'clientId', i18nKey: 'client_id', type: 'text', visible: (a) => a === 'entra_id' },
  { key: 'clientSecret', i18nKey: 'client_secret', type: 'secret', visible: (a) => a === 'entra_id' },
  { key: 'authority_host', i18nKey: 'authority_host', type: 'text', visible: (a) => a === 'entra_id' },
  { key: 'endpoint_url', i18nKey: 'endpoint_url', type: 'text' },
];

// CREDENTIALS_BY_AUTH lists the credential keys each method owns, so switching method
// never leaves a stale credential of the previous one in the saved config.
export const CREDENTIALS_BY_AUTH: Record<AuthMethod, readonly string[]> = {
  account_key: ['account_key'],
  sas_token: ['sas_token'],
  entra_id: ['tenantId', 'clientId', 'clientSecret', 'authority_host'],
};

// authOf reads the selected method; the backend treats an unset value as the account key.
export function authOf(value: Record<string, string>): AuthMethod {
  const v = value['auth_method'];
  return v === 'sas_token' || v === 'entra_id' ? v : 'account_key';
}
