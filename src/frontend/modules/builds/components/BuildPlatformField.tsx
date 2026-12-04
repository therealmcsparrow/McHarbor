// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { FormField } from '@resources/components/ui/FormField';
import { MultiSelect } from '@resources/components/ui/MultiSelect';
import type { BuilderMultiPlatform } from '../hooks/useBuilds';
import type { DraftProblem } from '../hooks/buildDraft';

// Platform strings are API machine values (os/arch[/variant]) and are not translated.
const PLATFORMS = [
  'linux/amd64',
  'linux/arm64',
  'linux/arm/v7',
  'linux/arm/v6',
  'linux/386',
  'linux/ppc64le',
  'linux/s390x',
  'linux/riscv64',
];

type BuildPlatformFieldProps = {
  value: string[];
  onChange: (next: string[]) => void;
  builderMultiPlatform?: BuilderMultiPlatform;
  problem: DraftProblem | null;
};

export function BuildPlatformField({ value, onChange, builderMultiPlatform, problem }: BuildPlatformFieldProps) {
  const { t } = useTranslation('images');
  const options = PLATFORMS.map((p) => ({ value: p, label: p }));
  const capability =
    builderMultiPlatform && builderMultiPlatform !== 'ready' ? t(`builds.multiPlatform.${builderMultiPlatform}`) : null;
  return (
    <FormField label={t('builds.field.platform')} description={t('builds.field.platformHint')}>
      <MultiSelect
        value={value}
        onChange={onChange}
        options={options}
        allowCustom
        emptyLabel={t('builds.field.platformNative')}
        ariaLabel={t('builds.field.platform')}
      />
      {problem ? (
        <p role="alert" className="mt-1 text-xs text-destructive">
          {t(problem)}
        </p>
      ) : (
        capability && <p className="mt-1 text-xs text-muted-foreground">{capability}</p>
      )}
    </FormField>
  );
}
