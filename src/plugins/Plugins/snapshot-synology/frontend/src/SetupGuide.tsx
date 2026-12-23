// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// SetupGuide for snapshot-synology. Walks the operator through the
// DSM-side prerequisites: enabling the Backup Service API, creating
// an app-specific password, and selecting the share to snapshot.

import { Section, Field } from '@resources/components/ui/Form';
import { Alert } from '@resources/components/ui/Alert';
import type { Translate } from './index';

// The host flattens a plugin's texts to dotted keys and drops lists, so the steps are numbered.
const STEPS = ['1', '2', '3', '4', '5'];
const STEP_WITH_CODE = '4';

export function SetupGuide({ t }: { t: Translate }) {
  return (
    <div className="space-y-4">
      <Alert variant="info">{t('setup.intro')}</Alert>
      <Section title={t('setup.title')}>
        {STEPS.map((step) => (
          <Field key={step} label={t(`setup.steps.${step}.title`)} description={t(`setup.steps.${step}.body`)}>
            {step === STEP_WITH_CODE ? (
              <pre className="rounded border border-border bg-muted/30 px-3 py-2 font-mono text-xs whitespace-pre-wrap">
                {t(`setup.steps.${step}.code`)}
              </pre>
            ) : null}
          </Field>
        ))}
      </Section>
    </div>
  );
}
