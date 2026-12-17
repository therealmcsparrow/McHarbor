// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { authOf } from './fields';

type T = (key: string, vars?: Record<string, unknown>) => string;

export type SetupGuideProps = {
  value?: Record<string, string>;
  t?: T;
};

// SetupGuide is the walkthrough beside the form: two steps every method shares, one step
// for the selected sign-in method, then the test.
export function SetupGuide({ value, t: hostT }: SetupGuideProps) {
  const t: T = hostT ?? ((key) => key);
  const auth = authOf(value ?? {});
  const steps = ['guide.step.account', 'guide.step.container', `guide.step.auth.${auth}`, 'guide.step.test'];

  return (
    <div className="space-y-6">
      <div>
        <p className="text-sm font-medium text-foreground">{t('guide.heading')}</p>
        <p className="text-sm text-muted-foreground">{t('guide.intro')}</p>
      </div>
      <ol className="space-y-4">
        {steps.map((step, idx) => (
          <li key={step} className="flex items-start gap-3 rounded-lg border border-border bg-card p-4">
            <div className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-primary/10 text-primary">
              {idx + 1}
            </div>
            <div className="flex-1 space-y-1">
              <p className="text-sm font-medium text-foreground">{t(`${step}.title`)}</p>
              <p className="text-sm text-muted-foreground">{t(`${step}.body`)}</p>
            </div>
          </li>
        ))}
      </ol>
      <div className="rounded-lg border border-border bg-muted/30 p-4">
        <p className="text-sm text-muted-foreground">{t('guide.footer')}</p>
      </div>
    </div>
  );
}

export default SetupGuide;
