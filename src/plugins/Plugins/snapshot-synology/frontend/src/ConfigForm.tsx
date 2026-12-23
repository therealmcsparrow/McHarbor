// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// ConfigForm for the snapshot-synology plugin. Renders the DSM
// connection fields (URL, username, password, share, certificate
// toggle) and bubbles typed values up to the host dialog via
// `onChange`. The host owns submit, validation, and audit.

import { Input } from '@resources/components/ui/Input';
import { Switch } from '@resources/components/ui/Switch';
import { Stack } from '@resources/components/ui/Layout';
import { Section, Field } from '@resources/components/ui/Form';
import { Alert } from '@resources/components/ui/Alert';
import type { Translate } from './index';

export interface ConfigFormProps {
  value: Record<string, string>;
  onChange: (next: Record<string, string>) => void;
  /** The host never sends a stored secret back; a blank one on save keeps it. */
  editing: boolean;
  t: Translate;
}

const DSM_URL_EXAMPLE = 'https://nas.local:5001';
const SHARE_EXAMPLE = 'backups';

const STORED_SECRET = '••••••••';

export function ConfigForm({ value, onChange, editing, t }: ConfigFormProps) {
  const set = (key: string, next: string) => {
    onChange({ ...value, [key]: next });
  };

  return (
    <Stack>
      <Section title={t('form.connectionSection')}>
        <Field label={t('form.dsmUrl.label')} description={t('form.dsmUrl.help')}>
          <Input
            value={value.dsm_url ?? ''}
            onChange={(e) => set('dsm_url', e.target.value)}
            placeholder={DSM_URL_EXAMPLE}
            type="url"
          />
        </Field>
        <Field label={t('form.username.label')} description={t('form.username.help')}>
          <Input
            value={value.username ?? ''}
            onChange={(e) => set('username', e.target.value)}
            autoComplete="username"
          />
        </Field>
        <Field label={t('form.password.label')} description={t('form.password.help')}>
          <Input
            value={value.password ?? ''}
            onChange={(e) => set('password', e.target.value)}
            type="password"
            placeholder={editing ? STORED_SECRET : undefined}
            autoComplete="new-password"
          />
        </Field>
      </Section>

      <Section title={t('form.targetSection')}>
        <Field label={t('form.shareName.label')} description={t('form.shareName.help')}>
          <Input
            value={value.share_name ?? ''}
            onChange={(e) => set('share_name', e.target.value)}
            placeholder={SHARE_EXAMPLE}
          />
        </Field>
      </Section>

      <Section title={t('form.advancedSection')}>
        <Field label={t('form.ignoreCert.label')} description={t('form.ignoreCert.help')}>
          <Switch
            checked={value.ignore_certificate_errors === 'true'}
            onCheckedChange={(v) => set('ignore_certificate_errors', v ? 'true' : 'false')}
          />
        </Field>
      </Section>

      <Alert variant="info">{t('form.appPasswordHint')}</Alert>
    </Stack>
  );
}
