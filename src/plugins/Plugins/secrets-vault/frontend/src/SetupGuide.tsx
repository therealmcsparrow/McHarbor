// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import type { Translate } from './index';

// Commands and references are the same in every language, so they are not in the locale files.
const STEPS: { key: string; code?: string }[] = [
  {
    key: 'policy',
    code: `vault policy write mcharbor - <<EOF
path "secret/data/app/*" {
  capabilities = ["read"]
}
EOF`,
  },
  {
    key: 'login',
    code: `vault auth enable approle
vault write auth/approle/role/mcharbor token_policies=mcharbor token_ttl=10m secret_id_ttl=0 secret_id_num_uses=0
vault read auth/approle/role/mcharbor/role-id
vault write -f auth/approle/role/mcharbor/secret-id`,
  },
  {
    key: 'store',
    code: '{"role_id": "...", "secret_id": "..."}',
  },
  { key: 'fill' },
  {
    key: 'reference',
    code: '${secret:ext://bao/app/database#password}',
  },
];

export function SetupGuide({ t }: { t: Translate }) {
  return (
    <div className="space-y-3 text-sm">
      <h3 className="font-semibold text-foreground">{t('setup.title')}</h3>
      <ol className="ml-5 list-decimal space-y-3 text-muted-foreground marker:text-foreground">
        {STEPS.map(({ key, code }) => (
          <li key={key}>
            <p className="font-medium text-foreground">{t(`setup.${key}.title`)}</p>
            <p className="mt-1">{t(`setup.${key}.body`)}</p>
            {code && (
              <pre className="mt-2 rounded border border-border bg-muted/30 px-3 py-2 font-mono text-xs break-words whitespace-pre-wrap text-foreground">
                {code}
              </pre>
            )}
          </li>
        ))}
      </ol>
    </div>
  );
}
