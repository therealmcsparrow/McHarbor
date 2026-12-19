// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect, useId, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { IconList, IconX } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { FormField } from '@resources/components/ui/FormField';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { Select } from '@resources/components/ui/Select';
import { changeItem, chooseService, containsRef, isHostKind } from '../hooks/statusItemDraft';
import { useStatusServiceChoices } from '../hooks/useStatusServiceChoices';
import { useStatusSourceKinds, type StatusPageItemInput } from '../hooks/useStatusPages';

/** Select value of the "Enter manually" entry; no stack, container or plugin id is this long underscore token. */
const MANUAL = '__enter_manually__';

type RowProps = {
  item: StatusPageItemInput;
  environments: { value: string; label: string }[];
  onChange: (next: StatusPageItemInput) => void;
  onRemove: () => void;
};

/**
 * One service of a page, in the order the choices depend on each other: environment, kind,
 * then the service itself, then the name the public sees. Every field is a bare control with
 * its label above it, so the row lines up whatever the choices are.
 */
export function StatusItemRow({ item, environments, onChange, onRemove }: RowProps) {
  const { t, i18n } = useTranslation('statuspages');
  const uid = useId();
  const kinds = useStatusSourceKinds(item.environmentId);
  const { choices, loading } = useStatusServiceChoices(item.environmentId, item.kind);
  const [forcedManual, setForcedManual] = useState(false);
  const manual = forcedManual || (!loading && item.ref !== '' && !containsRef(choices, item.ref));

  const declared = kinds.data ?? [];
  const offered = declared.filter((k) => k.allowed);
  const kindOptions = [
    { value: 'stack', label: t('kind.stack') },
    { value: 'container', label: t('kind.container') },
    ...offered.map((k) => ({
      value: k.kind,
      label: i18n.exists(k.labelKey, { ns: k.labelNs }) ? i18n.t(k.labelKey, { ns: k.labelNs }) : k.kind,
    })),
  ];
  const unavailable = !isHostKind(item.kind) && !offered.some((k) => k.kind === item.kind) && !kinds.isLoading;
  if (unavailable) {
    // Three different reasons the stored kind is not offered here, each with its own text.
    let key = 'editor.providerMissing';
    if (kinds.isError) key = 'editor.kindsFailed';
    else if (declared.some((k) => k.kind === item.kind)) key = 'editor.kindNoPermission';
    kindOptions.push({ value: item.kind, label: t(key, { kind: item.kind }) });
  }

  // After an environment change the kind may not be offered in the new one; once that
  // environment's kinds are known the row falls back to a kind it does offer.
  const resetOnLoad = useRef(false);
  useEffect(() => {
    if (!resetOnLoad.current || !kinds.isSuccess) return;
    resetOnLoad.current = false;
    if (!isHostKind(item.kind) && !offered.some((k) => k.kind === item.kind)) {
      onChange({ ...item, kind: 'stack', ref: '' });
    }
  });

  const update = (patch: Partial<StatusPageItemInput>) => {
    if (patch.environmentId !== undefined && patch.environmentId !== item.environmentId) resetOnLoad.current = true;
    const next = changeItem(item, patch);
    if (next.ref === '' && item.ref !== '') setForcedManual(false);
    onChange(next);
  };
  const pickService = (value: string) => {
    if (value === MANUAL) {
      setForcedManual(true);
      onChange({ ...item, ref: '' });
      return;
    }
    const choice = choices.find((c) => c.value === value);
    if (choice) onChange(chooseService(item, choice));
  };

  return (
    <div className="grid items-start gap-3 rounded-md border border-border p-3 sm:grid-cols-[minmax(0,1fr)_9rem_minmax(0,1.3fr)_minmax(0,1fr)_auto]">
      <FormField label={t('editor.environment')}>
        <Select
          value={item.environmentId}
          onChange={(value) => update({ environmentId: value })}
          options={environments}
          ariaLabel={t('editor.environment')}
        />
      </FormField>
      <FormField label={t('editor.kind')}>
        <Select
          value={item.kind}
          onChange={(value) => update({ kind: value })}
          options={kindOptions}
          ariaLabel={t('editor.kind')}
        />
      </FormField>
      <div className="space-y-1.5">
        <Label htmlFor={manual ? `${uid}-ref` : undefined}>{t('editor.service')}</Label>
        {manual ? (
          <div className="flex gap-2">
            <Input
              id={`${uid}-ref`}
              value={item.ref}
              maxLength={255}
              placeholder={t('editor.manualRef')}
              onChange={(e) => onChange({ ...item, ref: e.target.value })}
            />
            <Button
              variant="ghost"
              size="icon"
              aria-label={t('editor.chooseFromList')}
              onClick={() => {
                setForcedManual(false);
                onChange({ ...item, ref: '' });
              }}
            >
              <IconList className="size-4" aria-hidden="true" />
            </Button>
          </div>
        ) : (
          <Select
            value={item.ref}
            onChange={pickService}
            options={[...choices, { value: MANUAL, label: t('editor.enterManually') }]}
            placeholder={loading || choices.length > 0 ? t('editor.servicePlaceholder') : t('editor.serviceNone')}
            ariaLabel={t('editor.service')}
          />
        )}
      </div>
      <FormField label={t('editor.displayName')} htmlFor={`${uid}-name`}>
        <Input
          id={`${uid}-name`}
          value={item.displayName}
          maxLength={80}
          placeholder={t('editor.displayNamePlaceholder')}
          onChange={(e) => onChange({ ...item, displayName: e.target.value })}
        />
      </FormField>
      <div className="space-y-1.5">
        <span aria-hidden="true" className="block text-sm">
          &nbsp;
        </span>
        <Button variant="ghost" size="icon" aria-label={t('editor.removeService')} onClick={onRemove}>
          <IconX className="size-4" aria-hidden="true" />
        </Button>
      </div>
    </div>
  );
}
