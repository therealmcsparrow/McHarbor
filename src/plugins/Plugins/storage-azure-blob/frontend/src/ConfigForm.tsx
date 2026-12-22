// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { AUTH_METHODS, BETA_METHODS, CREDENTIALS_BY_AUTH, FIELDS, authOf, type AuthMethod } from './fields';

type T = (key: string, vars?: Record<string, unknown>) => string;

export type ConfigFormProps = {
  value: Record<string, string>;
  onChange: (next: Record<string, string>) => void;
  t?: T;
};

const INPUT =
  'flex h-9 w-full rounded-lg border border-input bg-background px-3 py-1 text-sm shadow-sm focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none';

export function ConfigForm({ value, onChange, t: hostT }: ConfigFormProps) {
  const t: T = hostT ?? ((key) => key);
  const auth = authOf(value);

  function update(key: string, next: string): void {
    onChange({ ...value, [key]: next });
  }

  function selectAuth(next: AuthMethod): void {
    const merged: Record<string, string> = { ...value, auth_method: next };
    // A client id means a different principal in each method (a service principal, a
    // user-assigned identity, a federated app), so only the authority host carries over.
    for (const method of AUTH_METHODS) {
      if (method === next) continue;
      for (const key of CREDENTIALS_BY_AUTH[method]) {
        if (key !== 'authority_host' || !CREDENTIALS_BY_AUTH[next].includes(key)) delete merged[key];
      }
    }
    onChange(merged);
  }

  const authId = 'storage-azure-blob-auth_method';
  return (
    <div className="space-y-4">
      <p className="text-sm text-muted-foreground">{t('config.intro')}</p>

      {FIELDS.slice(0, 3).map((f) => (
        <Field key={f.key} id={`storage-azure-blob-${f.key}`} descriptor={f} value={value[f.key] ?? ''} t={t} onChange={update} />
      ))}

      <div className="space-y-2">
        <label htmlFor={authId} className="text-sm font-medium text-foreground">
          {t('config.field.auth_method.label')}
        </label>
        <select
          id={authId}
          value={auth}
          onChange={(e) => selectAuth(e.currentTarget.value as AuthMethod)}
          className={INPUT}
          aria-describedby={`${authId}-help`}
        >
          {AUTH_METHODS.map((m) => (
            <option key={m} value={m}>
              {t(`config.field.auth_method.option.${m}`)}
              {BETA_METHODS.includes(m) ? ` (${t('config.beta')})` : ''}
            </option>
          ))}
        </select>
        <div id={`${authId}-help`} className="space-y-1 text-sm">
          <p className="text-muted-foreground">{t('config.field.auth_method.help')}</p>
          {BETA_METHODS.includes(auth) && <p className="text-warning">{t('config.field.auth_method.beta_note')}</p>}
        </div>
      </div>

      {FIELDS.slice(3)
        .filter((f) => !f.visible || f.visible(auth))
        .map((f) => (
          <Field key={f.key} id={`storage-azure-blob-${f.key}`} descriptor={f} value={value[f.key] ?? ''} t={t} onChange={update} />
        ))}
    </div>
  );
}

type FieldProps = {
  id: string;
  descriptor: (typeof FIELDS)[number];
  value: string;
  t: T;
  onChange: (key: string, next: string) => void;
};

function Field({ id, descriptor, value, t, onChange }: FieldProps) {
  const base = `config.field.${descriptor.i18nKey}`;
  const secret = descriptor.type === 'secret';
  return (
    <div className="space-y-2">
      <label htmlFor={id} className="text-sm font-medium text-foreground">
        {t(`${base}.label`)}
        {descriptor.required ? <span aria-hidden="true"> *</span> : null}
      </label>
      <input
        id={id}
        type={secret ? 'password' : 'text'}
        value={value}
        autoComplete="off"
        spellCheck={false}
        required={descriptor.required}
        aria-describedby={`${id}-help`}
        placeholder={t(`${base}.placeholder`)}
        onChange={(e) => onChange(descriptor.key, e.currentTarget.value)}
        className={INPUT}
      />
      <p id={`${id}-help`} className="text-sm text-muted-foreground">
        {t(`${base}.help`)}
      </p>
    </div>
  );
}

export default ConfigForm;
