// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { parseCoordinate } from '../hooks/useEnvironmentLocation';

export type LocationDraft = { latitude: string; longitude: string; label: string };

/** Turns the draft into a request body, or null when it is not valid to send. */
export function locationInputOf(draft: LocationDraft) {
  const latitude = parseCoordinate(draft.latitude, 90);
  const longitude = parseCoordinate(draft.longitude, 180);
  if (latitude === 'invalid' || longitude === 'invalid') return null;
  // Mirrors ValidateLocation in the backend's location.go: both coordinates or neither,
  // and neither clears the location, so the label goes with it.
  if ((latitude === null) !== (longitude === null)) return null;
  return { latitude, longitude, label: latitude === null ? '' : draft.label.trim() };
}

type Props = { draft: LocationDraft; onChange: (draft: LocationDraft) => void; disabled?: boolean };

export function EnvironmentLocationFields({ draft, onChange, disabled }: Props) {
  const { t } = useTranslation('environments');
  const invalid = locationInputOf(draft) === null;

  return (
    <fieldset className="space-y-3 border-t border-border pt-4" disabled={disabled}>
      <legend className="text-sm font-medium text-foreground">{t('edit.location')}</legend>
      <p className="text-xs text-muted-foreground">{t('edit.locationHint')}</p>
      <div className="grid grid-cols-2 gap-3">
        <div className="space-y-2">
          <Label htmlFor="edit-env-lat">{t('edit.latitude')}</Label>
          <Input
            id="edit-env-lat"
            inputMode="decimal"
            value={draft.latitude}
            aria-invalid={invalid}
            onChange={(e) => onChange({ ...draft, latitude: e.target.value })}
          />
        </div>
        <div className="space-y-2">
          <Label htmlFor="edit-env-lng">{t('edit.longitude')}</Label>
          <Input
            id="edit-env-lng"
            inputMode="decimal"
            value={draft.longitude}
            aria-invalid={invalid}
            onChange={(e) => onChange({ ...draft, longitude: e.target.value })}
          />
        </div>
      </div>
      <div className="space-y-2">
        <Label htmlFor="edit-env-loc-label">{t('edit.locationLabel')}</Label>
        <Input
          id="edit-env-loc-label"
          maxLength={80}
          value={draft.label}
          placeholder={t('edit.locationLabelPlaceholder')}
          onChange={(e) => onChange({ ...draft, label: e.target.value })}
        />
      </div>
      {invalid && (
        <p role="alert" className="text-xs text-danger">
          {t('edit.locationInvalid')}
        </p>
      )}
    </fieldset>
  );
}
