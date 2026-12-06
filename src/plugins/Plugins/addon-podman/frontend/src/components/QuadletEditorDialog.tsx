// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { Input } from '@resources/components/ui/Input';
import { Label } from '@resources/components/ui/Label';
import { Textarea } from '@resources/components/ui/Textarea';
import { quadletDefaultPath, quadletTemplate } from '../dataRootDefaults';
import { useDataRootDefault } from '../hooks/useDataRootDefault';
import { useQuadletContent, useSaveQuadlet } from '../hooks/useQuadlets';
import { PODMAN_PERM } from '../permissions';
import { DataRootDefaultSwitch } from './DataRootDefaultSwitch';

/** The agent's unit-name grammar (core/agent/podman.go); the server checks it again. */
const NAME_PATTERN = /^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,99}\.(container|pod|kube)$/;

type Props = {
  /** null creates a new unit; a name edits that unit. */
  editing: string | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
};

export function QuadletEditorDialog({ editing, open: isOpen, onOpenChange }: Props) {
  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-2xl">
        {isOpen && <QuadletEditorLoader editing={editing} onDone={() => onOpenChange(false)} />}
      </DialogContent>
    </Dialog>
  );
}

function QuadletEditorLoader({ editing, onDone }: { editing: string | null; onDone: () => void }) {
  const { t } = useTranslation('podman');
  const content = useQuadletContent(editing);
  if (editing !== null && content.isLoading) {
    return <p className="text-sm text-muted-foreground">{t('common.loading', { ns: 'common' })}</p>;
  }
  // The form mounts once the text is known, so its state starts from it rather than syncing to it.
  return <QuadletEditorForm editing={editing} initial={content.data?.content ?? ''} onDone={onDone} />;
}

function QuadletEditorForm({
  editing,
  initial,
  onDone,
}: {
  editing: string | null;
  initial: string;
  onDone: () => void;
}) {
  const { t } = useTranslation('podman');
  const save = useSaveQuadlet();
  const defaults = useDataRootDefault();
  const creating = editing === null;
  const [unitName, setUnitName] = useState(editing ?? '');
  const [choice, setChoice] = useState<boolean | null>(null);
  // null while the text still follows the data-root template; a new unit's text is the
  // template until the operator types in it, an existing unit's text is its file.
  const [edited, setEdited] = useState<string | null>(creating ? null : initial);
  const nameValid = NAME_PATTERN.test(unitName);
  const offered = creating && defaults.root !== '';
  const useDefault = offered && defaults.allowed && (choice ?? true);
  const defaultPath = quadletDefaultPath(defaults.root, unitName);
  const text = edited ?? (useDefault && defaultPath !== null ? quadletTemplate(unitName, defaultPath) : '');
  return (
    <>
      <DialogHeader>
        <DialogTitle>{editing ? t('quadlets.editTitle', { name: editing }) : t('quadlets.createTitle')}</DialogTitle>
        <DialogDescription>{t('quadlets.editorDescription')}</DialogDescription>
      </DialogHeader>
      <div className="flex flex-col gap-3">
        <Label htmlFor="podman-quadlet-name">{t('quadlets.nameLabel')}</Label>
        <Input
          id="podman-quadlet-name"
          value={unitName}
          disabled={editing !== null}
          onChange={(e) => setUnitName(e.target.value)}
          placeholder={t('quadlets.namePlaceholder')}
          aria-invalid={unitName !== '' && !nameValid}
        />
        <p className="text-xs text-muted-foreground">{t('quadlets.nameHint')}</p>
        {offered && (
          <DataRootDefaultSwitch
            checked={useDefault}
            onCheckedChange={setChoice}
            allowed={defaults.allowed}
            path={defaultPath}
          />
        )}
        <Label htmlFor="podman-quadlet-content">{t('quadlets.contentLabel')}</Label>
        <Textarea
          id="podman-quadlet-content"
          className="min-h-[300px] font-mono text-xs"
          value={text}
          onChange={(e) => setEdited(e.target.value)}
          placeholder={t('quadlets.contentPlaceholder')}
        />
      </div>
      <DialogFooter>
        <Button variant="outline" onClick={onDone}>
          {t('actions.cancel', { ns: 'common' })}
        </Button>
        <Button
          permission={PODMAN_PERM.QUADLETS_MANAGE}
          disabled={!nameValid || text.trim() === '' || save.isPending}
          onClick={() => save.mutate({ name: unitName, content: text }, { onSuccess: onDone })}
        >
          {t('actions.save', { ns: 'common' })}
        </Button>
      </DialogFooter>
    </>
  );
}
