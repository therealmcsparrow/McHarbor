// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import {
  Dialog,
  DialogBody,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@resources/components/ui/Dialog';
import { FormField } from '@resources/components/ui/FormField';
import { Input } from '@resources/components/ui/Input';
import { Select } from '@resources/components/ui/Select';
import { Switch } from '@resources/components/ui/Switch';
import { Textarea } from '@resources/components/ui/Textarea';
import { ReadableScheduleField } from '@resources/components/ReadableScheduleField';
import { PERM } from '@core/auth/permissionKeys';
import { usePermissionGate } from '@resources/hooks/usePermissionGate';
import { useEnvironmentStore } from '@resources/stores/environment';
import { useBuilders, useSaveBuildDefinition, type BuildBuilderKind, type BuildDefinition } from '../hooks/useBuilds';
import { draftFrom, draftProblem, emptyDraft, inputFrom, type BuildDraft } from '../hooks/buildDraft';
import { BuildPlatformField } from './BuildPlatformField';

type BuildEditorDialogProps = {
  open: boolean;
  definition: BuildDefinition | null;
  onClose: () => void;
};

export function BuildEditorDialog({ open: isOpen, definition, onClose }: BuildEditorDialogProps) {
  return (
    <Dialog open={isOpen} onOpenChange={(next) => !next && onClose()}>
      {isOpen && <BuildEditorBody key={definition?.id ?? 'new'} definition={definition} onClose={onClose} />}
    </Dialog>
  );
}

const BUILDER_KINDS: BuildBuilderKind[] = ['dockerfile', 'railpack', 'nixpacks'];

const TAG_PLACEHOLDERS = '{{commit}} {{short_commit}} {{date}} {{ref}}';

const PLACEHOLDER = {
  repoUrl: 'https://github.com/org/app.git',
  gitTokenRef: '${secret:GIT_TOKEN}',
  repository: 'registry.example.com/team/app',
};

type TextKey = {
  [K in keyof BuildDraft]: BuildDraft[K] extends string ? K : never;
}[keyof BuildDraft];

type DraftInputProps = {
  field: TextKey;
  label: string;
  hint?: string;
  placeholder?: string;
  draft: BuildDraft;
  onChange: (field: TextKey, value: string) => void;
};

function DraftInput({ field, label, hint, placeholder, draft, onChange }: DraftInputProps) {
  return (
    <FormField label={label} htmlFor={`build-${field}`} description={hint}>
      <Input
        id={`build-${field}`}
        value={draft[field]}
        placeholder={placeholder}
        onChange={(e) => onChange(field, e.target.value)}
      />
    </FormField>
  );
}

function BuildEditorBody({ definition, onClose }: { definition: BuildDefinition | null; onClose: () => void }) {
  const { t } = useTranslation('images');
  const builders = useBuilders();
  const environments = useEnvironmentStore((s) => s.environments);
  const save = useSaveBuildDefinition();
  const stacksGate = usePermissionGate(PERM.STACKS_MANAGE);
  const firstBuilder = builders.data?.[0]?.environmentId ?? '';
  const [draft, setDraft] = useState<BuildDraft>(() => (definition ? draftFrom(definition) : emptyDraft(firstBuilder)));

  const set = <K extends keyof BuildDraft>(key: K, value: BuildDraft[K]) =>
    setDraft((current) => ({ ...current, [key]: value }));
  const field = { draft, onChange: (key: TextKey, value: string) => set(key, value) };

  const builderOptions = (builders.data ?? []).map((b) => ({
    value: b.environmentId,
    label: environments.find((env) => env.id === b.environmentId)?.name ?? b.environmentId,
  }));
  const builderId = draft.builderEnvironmentId || firstBuilder;
  const builderMultiPlatform = builders.data?.find((b) => b.environmentId === builderId)?.multiPlatform;
  const problem = draftProblem(draft, builderMultiPlatform);
  const platformProblem = problem?.startsWith('builds.multiPlatform.') ? problem : null;
  const builderProblem = problem?.startsWith('builds.builder.') ? problem : null;

  const submit = () =>
    save.mutate(
      { id: definition?.id ?? null, input: inputFrom({ ...draft, builderEnvironmentId: builderId }) },
      { onSuccess: onClose },
    );

  return (
    <DialogContent className="max-w-3xl">
      <DialogHeader>
        <DialogTitle>{definition ? t('builds.editor.editTitle') : t('builds.editor.createTitle')}</DialogTitle>
        <DialogDescription>{t('builds.editor.description')}</DialogDescription>
      </DialogHeader>
      <DialogBody className="space-y-6">
        <div className="grid gap-5 sm:grid-cols-2">
          <DraftInput field="name" label={t('builds.field.name')} {...field} />
          <FormField label={t('builds.field.builder')} description={t('builds.field.builderHint')}>
            <Select
              value={builderId}
              onChange={(value) => set('builderEnvironmentId', value)}
              options={builderOptions}
              placeholder={t('builds.field.noBuilders')}
              ariaLabel={t('builds.field.builder')}
            />
          </FormField>
          <DraftInput field="repoUrl" label={t('builds.field.repoUrl')} placeholder={PLACEHOLDER.repoUrl} {...field} />
          <DraftInput field="ref" label={t('builds.field.ref')} hint={t('builds.field.refHint')} {...field} />
          <DraftInput field="gitUsername" label={t('builds.field.gitUsername')} {...field} />
          <DraftInput
            field="gitTokenRef"
            label={t('builds.field.gitToken')}
            hint={t('builds.field.secretHint')}
            placeholder={PLACEHOLDER.gitTokenRef}
            {...field}
          />
          <DraftInput field="contextPath" label={t('builds.field.contextPath')} {...field} />
          <FormField label={t('builds.field.buildWith')} description={t('builds.field.buildWithHint')}>
            <Select
              value={draft.builder}
              onChange={(value) => set('builder', value as BuildBuilderKind)}
              options={BUILDER_KINDS.map((kind) => ({ value: kind, label: t(`builds.builderKind.${kind}`) }))}
              ariaLabel={t('builds.field.buildWith')}
            />
          </FormField>
          {draft.builder === 'dockerfile' && (
            <>
              <DraftInput
                field="dockerfilePath"
                label={t('builds.field.dockerfilePath')}
                hint={t('builds.field.dockerfileHint')}
                {...field}
              />
              <DraftInput field="target" label={t('builds.field.target')} {...field} />
            </>
          )}
          <BuildPlatformField
            value={draft.platforms}
            onChange={(next) => set('platforms', next)}
            builderMultiPlatform={builderMultiPlatform}
            problem={platformProblem}
          />
          <DraftInput
            field="repository"
            label={t('builds.field.repository')}
            placeholder={PLACEHOLDER.repository}
            {...field}
          />
        </div>
        <div className="grid gap-5 sm:grid-cols-2">
          <FormField
            label={t('builds.field.tags')}
            htmlFor="build-tags"
            description={t('builds.field.tagsHint', { placeholders: TAG_PLACEHOLDERS })}
          >
            <Textarea
              id="build-tags"
              rows={4}
              className="font-mono"
              value={draft.tagsText}
              onChange={(e) => set('tagsText', e.target.value)}
            />
          </FormField>
          <FormField
            label={t('builds.field.buildArgs')}
            htmlFor="build-args"
            description={t('builds.field.buildArgsHint')}
          >
            <Textarea
              id="build-args"
              rows={4}
              className="font-mono"
              value={draft.buildArgsText}
              onChange={(e) => set('buildArgsText', e.target.value)}
            />
          </FormField>
        </div>
        <div className="flex flex-wrap gap-6">
          <label className="flex items-center gap-2 text-sm text-foreground">
            <Switch checked={draft.push} onCheckedChange={(checked) => set('push', checked)} />
            {t('builds.field.push')}
          </label>
          <label className="flex items-center gap-2 text-sm text-foreground">
            <Switch checked={draft.noCache} onCheckedChange={(checked) => set('noCache', checked)} />
            {t('builds.field.noCache')}
          </label>
          <label className="flex items-center gap-2 text-sm text-foreground">
            <Switch checked={draft.scheduleEnabled} onCheckedChange={(checked) => set('scheduleEnabled', checked)} />
            {t('builds.field.scheduleEnabled')}
          </label>
          {/* After a push, postbuild.go redeploys as the definition's creator and skips, as not_permitted,
              any stack that user lacks stacks.manage on, so the switch asks for that key. */}
          <label className="flex items-center gap-2 text-sm text-foreground" title={stacksGate.reason}>
            <Switch
              checked={draft.redeployStacks}
              disabled={stacksGate.denied}
              onCheckedChange={(checked) => set('redeployStacks', checked)}
            />
            {t('builds.field.redeployStacks')}
          </label>
          {draft.builder !== 'dockerfile' && (
            <label
              className="flex items-center gap-2 text-sm text-foreground"
              title={t('builds.field.planNetworkHint')}
            >
              <Switch checked={draft.planNetwork} onCheckedChange={(checked) => set('planNetwork', checked)} />
              {t('builds.field.planNetwork')}
            </label>
          )}
        </div>
        {draft.builder !== 'dockerfile' && (
          <p className="text-xs text-muted-foreground">{t('builds.field.planNetworkHint')}</p>
        )}
        {draft.builder === 'railpack' && (
          <p className="text-xs text-muted-foreground">{t('builds.builder.railpackLocalOnly')}</p>
        )}
        {builderProblem && (
          <p role="alert" className="text-xs text-destructive">
            {t(builderProblem)}
          </p>
        )}
        {draft.redeployStacks && (
          <p className="text-xs text-muted-foreground">{t('builds.field.redeployStacksHint')}</p>
        )}
        {draft.scheduleEnabled && (
          <ReadableScheduleField
            value={draft.schedule}
            label={t('builds.field.schedule')}
            hint={t('builds.field.scheduleHint')}
            onChange={(cron) => set('schedule', cron)}
          />
        )}
      </DialogBody>
      <DialogFooter>
        <Button variant="outline" onClick={onClose}>
          {t('actions.cancel', { ns: 'common' })}
        </Button>
        <Button
          permission={PERM.BUILDS_MANAGE}
          disabled={save.isPending || !builderId || problem !== null}
          onClick={submit}
        >
          {t('actions.save', { ns: 'common' })}
        </Button>
      </DialogFooter>
    </DialogContent>
  );
}
