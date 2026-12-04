// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api, type PaginatedData } from '@core/api/client';
import { useEnvironmentStore } from '@resources/stores/environment';
import { assertSuccess } from '@resources/utils/api-mutation';

export type SBOMFormat = 'cyclonedx-json' | 'spdx-json';

/** Must stay in sync with `SBOMRecord` in modules/scans/sbom_store.go. */
export type SBOMRecord = {
  id: string;
  imageDigest: string;
  format: SBOMFormat;
  imageRef: string;
  scanner: string;
  environmentId: string;
  sizeBytes: number;
  packageCount: number;
  createdAt: string;
  updatedAt: string;
};

/** Must stay in sync with `SBOMImage` in modules/scans/sbom_service.go. */
export type SBOMImage = {
  imageDigest: string;
  sboms: SBOMRecord[];
  generatorFormats: SBOMFormat[];
  generatorScanners: string[];
};

export type SBOMPackage = {
  name: string;
  version: string;
  purl: string;
  type: string;
};

export type SBOMContainerRef = {
  environmentId: string;
  environmentName: string;
  containerId: string;
  containerName: string;
};

export type SBOMSearchHit = SBOMPackage & {
  imageDigest: string;
  imageRef: string;
  containers: SBOMContainerRef[];
};

export type SBOMSearchResult = {
  hits: SBOMSearchHit[];
  unreachable: string[];
};

export function useImageSBOM(imageRef: string) {
  const envId = useEnvironmentStore((s) => s.currentId);
  return useQuery({
    queryKey: ['sbom-image', envId, imageRef],
    queryFn: () =>
      api
        .get<SBOMImage>('/scans/sbom/image', { image: imageRef, ...(envId ? { env: envId } : {}) })
        .then(assertSuccess),
    enabled: !!imageRef,
  });
}

export function useSBOMPackages(imageRef: string, search: string, page: number, enabled: boolean) {
  const envId = useEnvironmentStore((s) => s.currentId);
  return useQuery({
    queryKey: ['sbom-packages', envId, imageRef, search, page],
    queryFn: () =>
      api
        .get<PaginatedData<SBOMPackage>>('/scans/sbom/packages', {
          image: imageRef,
          search,
          page: String(page),
          perPage: '50',
          ...(envId ? { env: envId } : {}),
        })
        .then(assertSuccess),
    enabled: enabled && !!imageRef,
  });
}

export function useGenerateSBOM(imageRef: string) {
  const { t } = useTranslation('images');
  const envId = useEnvironmentStore((s) => s.currentId);
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (format: SBOMFormat) =>
      api
        .post<SBOMRecord>('/scans/sbom' + (envId ? `?env=${encodeURIComponent(envId)}` : ''), { imageRef, format })
        .then(assertSuccess),
    meta: { error: t('sbom.generateFailed') },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ['sbom-image', envId, imageRef] });
      void queryClient.invalidateQueries({ queryKey: ['sbom-packages', envId, imageRef] });
    },
  });
}

/** The export route answers with the document itself, so a link downloads it with the session cookie. */
export function sbomDownloadURL(imageRef: string, format: SBOMFormat, envId: string | null | undefined): string {
  const params = new URLSearchParams({ image: imageRef, format });
  if (envId) params.set('env', envId);
  return `/api/scans/sbom/document?${params}`;
}

export function useSBOMSearch(query: string, below: string) {
  return useQuery({
    queryKey: ['sbom-search', query, below],
    queryFn: () =>
      api.get<SBOMSearchResult>('/scans/sbom/search', { q: query, ...(below ? { below } : {}) }).then(assertSuccess),
    enabled: query.trim().length > 0,
  });
}
