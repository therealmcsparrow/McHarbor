// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { IconFolderOpen } from '@tabler/icons-react';
import { useTranslation } from 'react-i18next';
import { PERM } from '@core/auth/permissionKeys';
import { Button } from '@resources/components/ui/Button';
import { cn } from '@resources/utils/cn';
import { HostPathBrowseDialog } from './HostPathBrowseDialog';

export type HostPathBrowseButtonProps = {
  envId: string;
  /** The field's current value; an absolute path is where the picker opens. */
  value: string;
  onSelect: (path: string) => void;
  disabled?: boolean;
  className?: string;
};

/** The folder-picker button that sits at the right of a host-path field. */
export function HostPathBrowseButton({ envId, value, onSelect, disabled, className }: HostPathBrowseButtonProps) {
  const { t } = useTranslation('common');
  const [isOpen, setIsOpen] = useState(false);
  const noEnv = envId === '';

  return (
    <>
      <Button
        variant="outline"
        size="icon"
        aria-label={t('hostBrowse.browse')}
        tooltip={noEnv ? t('hostBrowse.noEnvironment') : undefined}
        permission={PERM.DATA_ROOT_BROWSE}
        permissionEnvironmentId={noEnv ? undefined : envId}
        disabled={disabled || noEnv}
        onClick={() => setIsOpen(true)}
        className={cn('shrink-0', className)}
      >
        <IconFolderOpen className="size-4" />
      </Button>
      {/* Mounted only while open, so each opening starts from the field's current value. */}
      {isOpen && (
        <HostPathBrowseDialog
          envId={envId}
          open={isOpen}
          onOpenChange={setIsOpen}
          initialPath={value}
          onSelect={onSelect}
        />
      )}
    </>
  );
}
