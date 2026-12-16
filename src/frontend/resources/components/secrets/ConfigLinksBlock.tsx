// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { SecretField, type SecretFieldValue, type SecretLink } from './SecretField';
import { schemaSecretDecls } from './schema-secret-fields';

const GLOBAL_ONLY: ['global'] = ['global'];

type ConfigLinksBlockProps = {
  /** The plugin's ConfigSchema; secret fields in it can be linked. */
  schema: unknown;
  /** The saved links of the row, by config field. */
  links?: Record<string, SecretLink>;
  onChange: (field: string) => (edit: SecretFieldValue) => void;
  /** Schema keys another form owns, such as a column credential. */
  exclude?: readonly string[];
  /** While the schema loads only saved links show, so the list does not jump. */
  loading?: boolean;
};

/**
 * Link and unlink for the plugin settings that hold a secret.
 *
 * Typing a value belongs to the plugin's own form, which the host cannot give a vault picker, so this
 * block only links, unlinks or creates a secret. It lists the schema's secret fields plus any field
 * already linked, so a link survives a schema change.
 */
export function ConfigLinksBlock({ schema, links, onChange, exclude, loading = false }: ConfigLinksBlockProps) {
  const { t } = useTranslation('secrets');
  const declared = loading ? [] : schemaSecretDecls(schema, exclude);
  const known = new Set(declared.map((decl) => decl.key));
  const extra = Object.keys(links ?? {})
    .filter((key) => !known.has(key))
    .map((key) => ({ key, label: key }));
  const fields = [...declared, ...extra];
  if (fields.length === 0) return null;

  return (
    <div className="space-y-3 rounded-lg border border-border bg-muted/30 p-3">
      <p className="text-xs font-medium text-foreground">{t('configLinks.title')}</p>
      {fields.map((field) => (
        <SecretField
          key={field.key}
          label={field.label}
          link={links?.[field.key] ?? null}
          onChange={onChange(field.key)}
          allowedScopes={GLOBAL_ONLY}
          linkOnly
        />
      ))}
    </div>
  );
}
