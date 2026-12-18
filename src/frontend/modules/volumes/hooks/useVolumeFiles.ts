// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api, type ApiResponse } from '@core/api/client';
import { postFormWithProgress } from '@resources/hooks/containerBackups/uploadWithProgress';
import { useEnvironmentStore } from '@resources/stores/environment';
import { apiErrorOf, assertSuccess } from '@resources/utils/api-mutation';
import { filenameFromDisposition, saveBlob } from '@resources/utils/download';

/** Mirrors `FileEntry` in modules/volumes/files_tar.go. */
export type VolumeFileEntry = {
  name: string;
  type: 'file' | 'dir' | 'symlink' | 'other';
  size: number;
  /** Octal permission bits, e.g. "0644". */
  mode: string;
  modTime: string;
  linkTarget?: string;
};

/** Mirrors `FileListing` in modules/volumes/files_service.go. */
export type VolumeFileListing = {
  path: string;
  entries: VolumeFileEntry[];
  truncated: boolean;
  runningContainers: string[];
};

/** Mirrors `TextFile` in modules/volumes/files_service.go. */
export type VolumeTextFile = {
  path: string;
  content: string;
  size: number;
  mode: string;
  modTime: string;
};

/** The editor opens UTF-8 files of at most 1 MiB; the server checks again. */
export const MAX_EDIT_BYTES = 1 << 20;

export const volumeFilesKey = (envId: string, volume: string, path: string) =>
  ['volume-files', envId, volume, path] as const;

const filesBase = (volume: string) => `/volumes/${encodeURIComponent(volume)}/files`;

function withEnv(envId: string, params: Record<string, string> = {}): Record<string, string> {
  return envId ? { ...params, env: envId } : params;
}

/** The path of entry `entryName` inside folder `dir`; "" is the volume root. */
export function joinVolumePath(dir: string, entryName: string): string {
  return dir === '' ? entryName : `${dir}/${entryName}`;
}

/** The folder above `path`; the root stays the root. */
export function parentVolumePath(path: string): string {
  const cut = path.lastIndexOf('/');
  return cut < 0 ? '' : path.slice(0, cut);
}

export function useVolumeFiles(volume: string, path: string, enabled = true) {
  const envId = useEnvironmentStore((s) => s.currentId);
  return useQuery({
    queryKey: volumeFilesKey(envId, volume, path),
    queryFn: () =>
      api.get<VolumeFileListing>(filesBase(volume), withEnv(envId, path ? { path } : {})).then(assertSuccess),
    enabled: enabled && volume !== '',
    placeholderData: keepPreviousData,
    retry: false,
  });
}

export function useVolumeFileContent(volume: string, path: string | null) {
  const envId = useEnvironmentStore((s) => s.currentId);
  return useQuery({
    queryKey: ['volume-file-content', envId, volume, path] as const,
    queryFn: () =>
      api.get<VolumeTextFile>(`${filesBase(volume)}/content`, withEnv(envId, { path: path ?? '' })).then(assertSuccess),
    enabled: path !== null,
    retry: false,
    gcTime: 0,
  });
}

function useInvalidateFiles(volume: string) {
  const queryClient = useQueryClient();
  return () =>
    queryClient.invalidateQueries({ queryKey: ['volume-files'], predicate: (q) => q.queryKey[2] === volume });
}

export function useSaveVolumeFile(volume: string) {
  const { t } = useTranslation('volumes');
  const envId = useEnvironmentStore((s) => s.currentId);
  const invalidate = useInvalidateFiles(volume);
  return useMutation({
    mutationFn: (vars: { path: string; content: string }) =>
      api.put(`${filesBase(volume)}/content?${new URLSearchParams(withEnv(envId))}`, vars).then(assertSuccess),
    meta: { success: t('files.toast.saved'), error: t('files.toast.saveFailed') },
    onSuccess: () => void invalidate(),
  });
}

export function useCreateVolumeFolder(volume: string) {
  const { t } = useTranslation('volumes');
  const envId = useEnvironmentStore((s) => s.currentId);
  const invalidate = useInvalidateFiles(volume);
  return useMutation({
    mutationFn: (path: string) =>
      api.post(`${filesBase(volume)}/folders?${new URLSearchParams(withEnv(envId))}`, { path }).then(assertSuccess),
    meta: { success: t('files.toast.folderCreated'), error: t('files.toast.folderFailed') },
    onSuccess: () => void invalidate(),
  });
}

export function useRenameVolumeFile(volume: string) {
  const { t } = useTranslation('volumes');
  const envId = useEnvironmentStore((s) => s.currentId);
  const invalidate = useInvalidateFiles(volume);
  return useMutation({
    mutationFn: (vars: { path: string; newName: string }) =>
      api.post(`${filesBase(volume)}/rename?${new URLSearchParams(withEnv(envId))}`, vars).then(assertSuccess),
    meta: { success: t('files.toast.renamed'), error: t('files.toast.renameFailed') },
    onSuccess: () => void invalidate(),
  });
}

export function useDeleteVolumeFile(volume: string) {
  const { t } = useTranslation('volumes');
  const envId = useEnvironmentStore((s) => s.currentId);
  const invalidate = useInvalidateFiles(volume);
  return useMutation({
    mutationFn: (path: string) => api.del(filesBase(volume), withEnv(envId, { path })).then(assertSuccess),
    meta: { success: t('files.toast.deleted') },
    onSuccess: () => void invalidate(),
  });
}

export function useUploadVolumeFiles(volume: string) {
  const { t } = useTranslation('volumes');
  const envId = useEnvironmentStore((s) => s.currentId);
  const invalidate = useInvalidateFiles(volume);
  const [progress, setProgress] = useState<number | null>(null);
  const mutation = useMutation({
    mutationFn: async (vars: { dir: string; files: File[]; overwrite: boolean }) => {
      const params = new URLSearchParams(withEnv(envId, vars.dir ? { path: vars.dir } : {}));
      if (vars.overwrite) params.set('overwrite', 'true');
      const form = new FormData();
      vars.files.forEach((file) => form.append('files', file, file.name));
      setProgress(0);
      return postFormWithProgress<{ uploaded: number }>(`/api${filesBase(volume)}/upload?${params}`, form, (p) =>
        setProgress(p.total > 0 ? Math.min(100, Math.round((p.loaded / p.total) * 100)) : null),
      );
    },
    meta: { error: t('files.toast.uploadFailed') },
    onSuccess: () => void invalidate(),
    onSettled: () => setProgress(null),
  });
  return { ...mutation, progress };
}

/**
 * downloadVolumeFile saves one file, or a folder as a tar. A refusal is thrown as the server's
 * own error, so the row can show its message rather than a status number.
 */
export async function downloadVolumeFile(envId: string, volume: string, entry: VolumeFileEntry, path: string) {
  const res = await api.download(`${filesBase(volume)}/download`, withEnv(envId, { path }));
  if (!res.ok) {
    const envelope = (await res.json().catch(() => ({ success: false }))) as ApiResponse<unknown>;
    throw apiErrorOf(envelope, res.status);
  }
  const fallback = entry.type === 'dir' ? `${entry.name}.tar` : entry.name;
  saveBlob(await res.blob(), filenameFromDisposition(res.headers.get('content-disposition'), fallback));
}
