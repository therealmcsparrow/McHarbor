// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useId } from 'react';
import { IconRestore } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { Switch } from '@resources/components/ui/Switch';
import { dataRootPreview, useDataRoot } from '@resources/hooks/useDataRoot';
import { cn } from '@resources/utils/cn';
import { HostPathBrowseButton } from './HostPathBrowseButton';

export type DataRootPathFieldProps = {
  envId: string;
  /** Top-level folder under the root, normally the stack or container name; empty while it is not typed yet. */
  workload: string;
  /** Path below the workload folder. */
  sub?: string;
  /** The explicit host path, used while `useDefault` is off. */
  value: string;
  onValueChange: (value: string) => void;
  useDefault: boolean;
  onUseDefaultChange: (useDefault: boolean) => void;
  /** Accessible name of the path input. */
  label: string;
  placeholder?: string;
  disabled?: boolean;
  className?: string;
};

/**
 * A host-path input that follows the environment's data root. With no root, or when the root cannot be
 * read, it is the plain input it replaces, so a form never loses the ability to type a path.
 */
export function DataRootPathField({
  envId,
  workload,
  sub,
  value,
  onValueChange,
  useDefault,
  onUseDefaultChange,
  label,
  placeholder,
  disabled,
  className,
}: DataRootPathFieldProps) {
  const { t } = useTranslation('common');
  const switchId = useId();
  const { data } = useDataRoot(envId);
  const root = data?.dataRoot ?? '';

  if (root === '') {
    return (
      <div className={cn('flex items-center gap-2', className)}>
        <Input
          value={value}
          onChange={(e) => onValueChange(e.target.value)}
          aria-label={label}
          placeholder={placeholder}
          disabled={disabled}
          className="flex-1 font-mono"
        />
        <HostPathBrowseButton envId={envId} value={value} onSelect={onValueChange} disabled={disabled} />
      </div>
    );
  }

  const pick = (picked: string) => {
    onValueChange(picked);
    if (useDefault) onUseDefaultChange(false);
  };

  const preview = dataRootPreview(root, workload || t('dataRoot.nameFallback'), sub);

  return (
    <div className={cn('space-y-1.5', className)}>
      <div className="flex items-center gap-2">
        <Input
          value={useDefault ? preview : value}
          readOnly={useDefault}
          onChange={(e) => onValueChange(e.target.value)}
          aria-label={label}
          disabled={disabled}
          className="flex-1 font-mono"
        />
        <HostPathBrowseButton envId={envId} value={useDefault ? root : value} onSelect={pick} disabled={disabled} />
        <Switch id={switchId} checked={useDefault} onCheckedChange={onUseDefaultChange} disabled={disabled} />
        <Label htmlFor={switchId} className="text-xs whitespace-nowrap text-muted-foreground">
          {t('dataRoot.useDefault')}
        </Label>
        {/* Kept in the layout while the default is on, so toggling never resizes the input. */}
        <Button
          variant="ghost"
          size="icon"
          aria-label={t('dataRoot.reset')}
          aria-hidden={useDefault || undefined}
          tabIndex={useDefault ? -1 : undefined}
          disabled={disabled || useDefault}
          onClick={() => onUseDefaultChange(true)}
          className={cn(useDefault && 'invisible')}
        >
          <IconRestore className="size-4 text-muted-foreground" />
        </Button>
      </div>
      <p
        aria-hidden={!useDefault || undefined}
        className={cn('text-xs text-muted-foreground', !useDefault && 'invisible')}
      >
        {t('dataRoot.fromEnvironment')}
      </p>
    </div>
  );
}
