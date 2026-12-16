// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button } from '@resources/components/ui/Button';
import { Dialog, DialogContent, DialogTitle, DialogDescription } from '@resources/components/ui/Dialog';
import {
  useCreateRegistry,
  useUpdateRegistry,
  useDeleteRegistry,
  type Registry,
  type CreateRegistryInput,
  type UpdateRegistryInput,
} from '../hooks/useRegistries';
import { SecretField, type SecretFieldValue, type SecretLink } from '@resources/components/secrets/SecretField';
import { useSecretEdits } from '@resources/components/secrets/secret-field-request';

type RegistryFormValues = { name: string; url: string; username: string };

export function AddRegistryDialog({
  open: isOpen,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useTranslation('docker');
  const createMutation = useCreateRegistry();
  const [form, setForm] = useState<RegistryFormValues>({ name: '', url: '', username: '' });
  const password = useSecretEdits<'password'>();
  const [resetKey, setResetKey] = useState(0);

  // The field unmounts with the dialog and forgets what was typed, so the pending edit goes with it.
  function handleOpenChange(next: boolean) {
    if (!next) {
      password.reset();
      setResetKey((key) => key + 1);
    }
    onOpenChange(next);
  }

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    const input: CreateRegistryInput = { ...form, ...password.request };
    createMutation.mutate(input, {
      onSuccess: () => {
        handleOpenChange(false);
        setForm({ name: '', url: '', username: '' });
      },
    });
  }

  return (
    <Dialog open={isOpen} onOpenChange={handleOpenChange}>
      <DialogContent>
        <DialogTitle>{t('registries.addTitle')}</DialogTitle>
        <DialogDescription>{t('registries.addDescription')}</DialogDescription>
        <form onSubmit={handleSubmit} className="mt-4 space-y-4">
          <RegistryFormFields
            form={form}
            onChange={setForm}
            link={null}
            onPasswordChange={password.onChange('password')}
            resetKey={resetKey}
          />
          <div className="flex justify-end gap-2">
            <Button type="button" variant="ghost" onClick={() => handleOpenChange(false)}>
              {t('common:actions.cancel')}
            </Button>
            <Button type="submit" disabled={createMutation.isPending || !form.name || !form.url}>
              {createMutation.isPending ? t('registries.adding') : t('common:actions.create')}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function EditRegistryDialog({
  open: isOpen,
  onOpenChange,
  registry,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  registry: Registry;
}) {
  const { t } = useTranslation('docker');
  const updateMutation = useUpdateRegistry();
  const [form, setForm] = useState<RegistryFormValues>({
    name: registry.name,
    url: registry.url,
    username: registry.username,
  });
  const password = useSecretEdits<'password'>();

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    // The server never sends the password back and only overwrites the stored one (or link) when a
    // password field is present, so an untouched field is omitted entirely.
    const input: UpdateRegistryInput = { ...form, ...password.request };
    updateMutation.mutate({ id: registry.id, input }, { onSuccess: () => onOpenChange(false) });
  }

  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogTitle>{t('registries.editTitle')}</DialogTitle>
        <DialogDescription>{t('registries.editDescription')}</DialogDescription>
        <form onSubmit={handleSubmit} className="mt-4 space-y-4">
          <RegistryFormFields
            form={form}
            onChange={setForm}
            link={registry.passwordLink ?? null}
            onPasswordChange={password.onChange('password')}
            passwordOptional
          />
          <div className="flex justify-end gap-2">
            <Button type="button" variant="ghost" onClick={() => onOpenChange(false)}>
              {t('common:actions.cancel')}
            </Button>
            <Button type="submit" disabled={updateMutation.isPending || !form.name || !form.url}>
              {updateMutation.isPending ? t('registries.saving') : t('common:actions.save')}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function DeleteRegistryDialog({
  open: isOpen,
  onOpenChange,
  registry,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  registry: Registry;
}) {
  const { t } = useTranslation('docker');
  const deleteMutation = useDeleteRegistry();

  return (
    <Dialog open={isOpen} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogTitle>{t('registries.removeTitle')}</DialogTitle>
        <DialogDescription>{t('registries.removeDescription')}</DialogDescription>
        <div className="mt-4 flex justify-end gap-2">
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            {t('common:actions.cancel')}
          </Button>
          <Button
            variant="destructive"
            disabled={deleteMutation.isPending}
            onClick={() =>
              deleteMutation.mutate(registry.id, {
                onSuccess: () => onOpenChange(false),
              })
            }
          >
            {t('common:actions.remove')}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}

function RegistryFormFields({
  form,
  onChange,
  link,
  onPasswordChange,
  resetKey,
  passwordOptional = false,
}: {
  form: RegistryFormValues;
  onChange: (form: RegistryFormValues) => void;
  link: SecretLink | null;
  onPasswordChange: (edit: SecretFieldValue) => void;
  resetKey?: number;
  passwordOptional?: boolean;
}) {
  const { t } = useTranslation('docker');

  return (
    <>
      <div>
        <label className="mb-1 block text-sm font-medium text-foreground">{t('registries.nameLabel')}</label>
        <input
          type="text"
          value={form.name}
          onChange={(e) => onChange({ ...form, name: e.target.value })}
          className="mc-control w-full rounded-lg border border-border bg-background px-3 text-sm text-foreground focus:border-primary focus:ring-1 focus:ring-primary"
          required
        />
      </div>
      <div>
        <label className="mb-1 block text-sm font-medium text-foreground">{t('registries.urlLabel')}</label>
        <input
          type="text"
          value={form.url}
          onChange={(e) => onChange({ ...form, url: e.target.value })}
          placeholder={t('registries.urlPlaceholder')}
          className="mc-control w-full rounded-lg border border-border bg-background px-3 text-sm text-foreground focus:border-primary focus:ring-1 focus:ring-primary"
          required
        />
      </div>
      <div>
        <label className="mb-1 block text-sm font-medium text-foreground">{t('registries.usernameLabel')}</label>
        <input
          type="text"
          value={form.username}
          onChange={(e) => onChange({ ...form, username: e.target.value })}
          className="mc-control w-full rounded-lg border border-border bg-background px-3 text-sm text-foreground focus:border-primary focus:ring-1 focus:ring-primary"
        />
      </div>
      <SecretField
        label={
          passwordOptional
            ? `${t('registries.passwordLabel')} (${t('common:labels.optional')})`
            : t('registries.passwordLabel')
        }
        link={link}
        onChange={onPasswordChange}
        allowedScopes={['global']}
        resetKey={resetKey}
      />
    </>
  );
}
