// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { IconHistory } from '@tabler/icons-react';
import { toast } from 'sonner';
import { PERM } from '@core/auth/permissionKeys';
import { Button } from '@resources/components/ui/Button';
import { Label } from '@resources/components/ui/Label';
import { Flex } from '@resources/components/ui/Layout';
import { NumberInput } from '@resources/components/ui/NumberInput';
import { Spinner } from '@resources/components/ui/Spinner';
import { Text as TypographyText } from '@resources/components/ui/Typography';
import { toNumberOrNull, toNumberText } from '@resources/utils/numberText';
import {
  DEFAULT_SIGN_IN_HISTORY_DAYS,
  MAX_SIGN_IN_HISTORY_DAYS,
  MIN_SIGN_IN_HISTORY_DAYS,
  useSaveSignInHistoryDays,
  useSignInHistoryDays,
} from '../hooks/useSignInHistoryDays';

/** How many days of sign-in history the daily prune keeps. */
export function SignInHistoryCard() {
  const { t } = useTranslation('security');
  const { data: stored, isLoading } = useSignInHistoryDays();
  const save = useSaveSignInHistoryDays();
  const [days, setDays] = useState('');
  const [error, setError] = useState('');

  const [synced, setSynced] = useState<typeof stored>(undefined);
  if (stored !== synced) {
    setSynced(stored);
    if (stored !== undefined) setDays(String(stored ?? DEFAULT_SIGN_IN_HISTORY_DAYS));
  }

  function handleSubmit(evt: FormEvent<HTMLFormElement>) {
    evt.preventDefault();
    const parsed = parseInt(days, 10);
    if (!Number.isFinite(parsed) || parsed < MIN_SIGN_IN_HISTORY_DAYS || parsed > MAX_SIGN_IN_HISTORY_DAYS) {
      setError(t('password.signInHistory.invalid', { min: MIN_SIGN_IN_HISTORY_DAYS, max: MAX_SIGN_IN_HISTORY_DAYS }));
      return;
    }
    setError('');
    save.mutate(parsed, { onSuccess: () => toast.success(t('toast.settingsSaved')) });
  }

  if (isLoading) {
    return (
      <Flex align="center" justify="center" className="py-8">
        <Spinner size="lg" />
      </Flex>
    );
  }

  return (
    <div className="space-y-6">
      <div>
        <Flex align="center" gap={2}>
          <IconHistory className="size-4 text-muted-foreground" />
          <h2 className="text-base font-semibold text-foreground">{t('password.signInHistory.title')}</h2>
        </Flex>
        <p className="mt-1 text-sm text-muted-foreground">{t('password.signInHistory.description')}</p>
      </div>

      {/* noValidate: the browser's own min/max bubble would replace the translated bounds message. */}
      <form className="max-w-md space-y-4" noValidate onSubmit={handleSubmit}>
        <div>
          <Label htmlFor="signin-history-days" className="mb-1.5 text-xs">
            {t('password.signInHistory.fieldLabel')}
          </Label>
          <NumberInput
            id="signin-history-days"
            nullable
            allowOutOfRange
            min={MIN_SIGN_IN_HISTORY_DAYS}
            max={MAX_SIGN_IN_HISTORY_DAYS}
            step={1}
            value={toNumberOrNull(days)}
            onChange={(next) => setDays(toNumberText(next))}
            disabled={save.isPending}
          />
          <TypographyText size="xs" tone="muted" className="mt-1">
            {t('password.signInHistory.hint', { min: MIN_SIGN_IN_HISTORY_DAYS, max: MAX_SIGN_IN_HISTORY_DAYS })}
          </TypographyText>
        </div>

        {error && (
          <div className="rounded-md border border-destructive/50 bg-destructive/10 p-3 text-xs text-destructive">
            {error}
          </div>
        )}

        <Button type="submit" permission={PERM.SETTINGS_MANAGE} disabled={save.isPending}>
          {save.isPending ? t('common:actions.saving') : t('common:actions.save')}
        </Button>
      </form>
    </div>
  );
}
