// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useEffect, useRef, useState } from 'react';
import { useHostEnvironment } from '../../hooks/useHostEnvironment';
import { useCreateContainer } from '../../hooks/useContainers';
import { useComputeNetworks } from '../../hooks/useComputeNetworks';
import { nicAttachment } from '../../utils/nicAttachment';
import type { AddressMode, Container, CreateContainerInput, InitSystem } from '../../types';
import type { CreatePrefill } from './prefill';

export const STEPS = ['source', 'profile', 'resources', 'network', 'setup', 'summary'] as const;
export type Step = (typeof STEPS)[number];

/** Where the rootfs comes from: an image already in the host's cache, or an OCI image pulled from a registry. */
export type SourceKind = 'image' | 'oci';

// cpuMax is cgroup v2's `cpu.max` as written: quota then period in microseconds,
// so '200000 100000' is two CPUs.
const PRESETS: Record<string, { memoryMb: number; cpuMax: string }> = {
  small: { memoryMb: 512, cpuMax: '100000 100000' },
  medium: { memoryMb: 2048, cpuMax: '200000 100000' },
  large: { memoryMb: 8192, cpuMax: '400000 100000' },
};

export type CreateContainerForm = ReturnType<typeof useCreateContainerForm>;

/** Holds every field of the create wizard so the step components stay presentational. */
export function useCreateContainerForm(
  environments: { id: string; name: string }[],
  onCreated: (id: string) => void,
  prefill?: CreatePrefill,
) {
  const create = useCreateContainer();
  // A create that succeeded with warnings holds the dialog open: they exist only in this response.
  const [warned, setWarned] = useState<Container | null>(null);

  const [step, setStep] = useState<Step>('source');
  // The host's topbar selection, not whatever sorted first — creating a guest
  // on a host the user had not chosen is the bug this fixes.
  const hostEnvironmentId = useHostEnvironment();
  const [environmentId, setEnvironmentId] = useState(
    prefill?.environmentId || hostEnvironmentId || environments[0]?.id || '',
  );
  const [ctName, setCtName] = useState('');
  const [imageId, setImageId] = useState('');
  const [sourceKind, setSourceKind] = useState<SourceKind>(prefill ? 'oci' : 'image');
  const [ociImage, setOciImage] = useState(prefill?.ociImage ?? '');
  // A vault secret and a stored registry login are exclusive: choosing one clears the other.
  const [registrySecret, setRegistrySecretValue] = useState('');
  const [registryId, setRegistryIdValue] = useState(prefill?.registryId ?? '');
  // The registry list can arrive after the dialog opens, which moves prefill.registryId from empty to
  // the single match. That late match applies only while the operator has not picked a login themselves.
  const registryTouched = useRef(false);
  const prefillRegistryId = prefill?.registryId ?? '';
  useEffect(() => {
    if (prefillRegistryId && !registryTouched.current) setRegistryIdValue(prefillRegistryId);
  }, [prefillRegistryId]);
  const setRegistrySecret = (secretName: string) => {
    registryTouched.current = true;
    setRegistrySecretValue(secretName);
    if (secretName) setRegistryIdValue('');
  };
  const setRegistryId = (id: string) => {
    registryTouched.current = true;
    setRegistryIdValue(id);
    if (id) setRegistrySecretValue('');
  };
  const [poolId, setPoolId] = useState(prefill?.poolId ?? '');
  const [poolBackend, setPoolBackend] = useState(prefill?.poolBackend ?? '');
  const [poolTarget, setPoolTarget] = useState(prefill?.poolTarget ?? '');
  const [initSystem, setInitSystem] = useState<InitSystem>(prefill?.initSystem ?? 'systemd');
  const [privileged, setPrivileged] = useState(false);
  const [nesting, setNesting] = useState(false);
  const [preset, setPreset] = useState(prefill ? 'custom' : 'medium');
  const [memoryMb, setMemoryMb] = useState(prefill?.memoryMb ?? 2048);
  const [cpuMax, setCpuMax] = useState(prefill?.cpuMax ?? '200000 100000');
  const [pidsMax, setPidsMax] = useState(prefill?.pidsMax ?? 4096);
  const [networkId, setNetworkId] = useState('');
  const [addressMode, setAddressMode] = useState<AddressMode>('dhcp');
  const [staticIp, setStaticIp] = useState('');
  const [staticGw, setStaticGw] = useState('');
  const [staticIpv6, setStaticIpv6] = useState('');
  const [staticGw6, setStaticGw6] = useState('');
  const [hostname, setHostname] = useState('');
  const [sshKeys, setSshKeys] = useState('');
  const [password, setPassword] = useState('');
  const [startAfterCreate, setStartAfterCreate] = useState(false);

  const { data: networks } = useComputeNetworks(environmentId || undefined);
  const network = networks?.find((entry) => entry.id === networkId);

  const macvlanIpv6 = network?.mode === 'macvlan' && network.ipv6Enabled !== false;

  const index = STEPS.indexOf(step);
  const last = index === STEPS.length - 1;

  const applyPreset = (key: string) => {
    setPreset(key);
    const values = PRESETS[key];
    if (values) {
      setMemoryMb(values.memoryMb);
      setCpuMax(values.cpuMax);
    }
  };

  // Without an SSH key or a password the only way in is the console. Not
  // refused — a container that runs one service and is never logged into is a
  // perfectly reasonable thing — but said out loud before it is created.
  const noWayIn = !sshKeys.trim() && !password;

  const submit = () => {
    const body: CreateContainerInput = {
      environmentId,
      name: ctName,
      imageId: sourceKind === 'image' ? imageId || undefined : undefined,
      oci:
        sourceKind === 'oci'
          ? { image: ociImage.trim(), registrySecret: registrySecret || undefined, registryId: registryId || undefined }
          : undefined,
      poolId,
      poolBackend,
      poolTarget,
      initSystem,
      privileged,
      nesting,
      limits: {
        memoryMaxBytes: memoryMb * 1024 * 1024,
        cpuMax,
        pidsMax,
        swapMaxBytes: 0,
      },
      nics: network
        ? [
            {
              networkId: network.id,
              ...nicAttachment(network),
              addressMode,
              staticIp: addressMode === 'static' ? staticIp : undefined,
              staticGw: addressMode === 'static' ? staticGw : undefined,
              staticIpv6: macvlanIpv6 && staticIpv6.trim() ? staticIpv6.trim() : undefined,
              staticGw6: macvlanIpv6 && staticIpv6.trim() && staticGw6.trim() ? staticGw6.trim() : undefined,
            },
          ]
        : undefined,
      hostname: hostname || ctName,
      sshKeys: sshKeys
        .split('\n')
        .map((key) => key.trim())
        .filter(Boolean),
      password: password || undefined,
      startAfterCreate,
    };

    create.mutate(body, {
      onSuccess: (created) => {
        if (!created) return;
        if (created.warnings?.length) setWarned(created);
        else onCreated(created.id);
      },
    });
  };

  return {
    create,
    warned,
    step,
    setStep,
    index,
    last,
    environments,
    environmentId,
    setEnvironmentId,
    ctName,
    setCtName,
    imageId,
    setImageId,
    sourceKind,
    setSourceKind,
    ociImage,
    setOciImage,
    registrySecret,
    setRegistrySecret,
    registryId,
    setRegistryId,
    sourceReady: sourceKind === 'oci' ? ociImage.trim() !== '' : imageId !== '',
    poolId,
    setPoolId,
    poolBackend,
    setPoolBackend,
    poolTarget,
    setPoolTarget,
    initSystem,
    setInitSystem,
    privileged,
    setPrivileged,
    nesting,
    setNesting,
    preset,
    setPreset,
    applyPreset,
    memoryMb,
    setMemoryMb,
    cpuMax,
    setCpuMax,
    pidsMax,
    setPidsMax,
    networks,
    network,
    networkId,
    setNetworkId,
    addressMode,
    setAddressMode,
    staticIp,
    setStaticIp,
    staticGw,
    setStaticGw,
    staticIpv6,
    setStaticIpv6,
    staticGw6,
    setStaticGw6,
    macvlanIpv6,
    hostname,
    setHostname,
    sshKeys,
    setSshKeys,
    password,
    setPassword,
    noWayIn,
    startAfterCreate,
    setStartAfterCreate,
    submit,
  };
}
