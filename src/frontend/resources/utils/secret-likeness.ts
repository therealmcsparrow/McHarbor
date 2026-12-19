// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// The move-to-vault detector. Its twin is modules/stacks/secretlike.go and both run
// src/contracts/secretlike/cases.yaml; the shape patterns mirror core/envredact.SensitiveValue.

const CREDENTIAL_URL = /[a-zA-Z][a-zA-Z0-9+.-]*:\/\/[^/\s:@]*:[^/\s@]+@/;
const KEY_VALUE =
  /("?[A-Za-z0-9_.-]*(password|passwd|pwd|secret|token|api[_-]?key|apikey|access[_-]?key|private[_-]?key|authorization|credential|kubeconfig|bearer)[A-Za-z0-9_.-]*"?\s*[:=]\s*)("[^"]*"|'[^']*'|[^\s,;&}"']+)/i;
const QUERY_CREDENTIAL =
  /([?&;](password|pass|pwd|token|secret|key|access_token|api_key|apikey|signature|sig)=)[^&;\s"]+/i;
const TOKEN_SHAPE =
  /(\bgh[pousr]_[A-Za-z0-9]{20,}|\bgithub_pat_[A-Za-z0-9_]{20,}|\bxox[abposr]-[A-Za-z0-9-]{10,}|\b(AKIA|ASIA)[0-9A-Z]{16}\b|\b[sr]k_live_[0-9A-Za-z]{16,}|\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}|LS0tLS1CRUdJTi[A-Za-z0-9+/=]*)/;
const WEBHOOK_URL =
  /https?:\/\/(hooks\.slack\.com\/(services|workflows|triggers)\/|(ptb\.|canary\.)?discord(app)?\.com\/api\/webhooks\/|[a-z0-9.-]*webhook\.office\.com\/|outlook\.office(365)?\.com\/webhook\/|hooks\.zapier\.com\/hooks\/)[^\s"']+/i;

const NAME_HINT = /PASSWORD|PASSWD|PWD|SECRET|TOKEN|KEY|PRIVATE|CREDENTIAL|AUTH|DSN/;
const BOOL = /^(true|false|yes|no|on|off)$/i;
const NUMBER = /^-?[0-9]+(\.[0-9]+)?$/;
const UUID = /^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$/;
const URL_AUTHORITY = /^[a-zA-Z][a-zA-Z0-9+.-]*:\/\/([^/?#]*)/;
const PATH = /^(\/|\.\/|\.\.\/|~\/|[A-Za-z]:[\\/])\S*$/;
const HEX = /^[0-9a-fA-F]{32,}$/;
const IMAGE_PATH =
  /^[a-z0-9]+([._-][a-z0-9]+)*(:[0-9]+)?(\/[a-z0-9]+([._-][a-z0-9]+)*)+(:[A-Za-z0-9_][A-Za-z0-9_.-]{0,127})?(@sha256:[a-f0-9]{64})?$/;
const IMAGE_TAG =
  /^[a-z0-9]+([._-][a-z0-9]+)*(:(latest|[0-9][A-Za-z0-9_.-]{0,127})(@sha256:[a-f0-9]{64})?|@sha256:[a-f0-9]{64})$/;

const KEY_EXEMPT = new Set(['TZ', 'PUID', 'PGID']);
const MIN_LENGTH = 20;
const MIN_ENTROPY = 4.0;

/** Mirrors envredact.SensitiveValue: a value whose shape alone is a credential. */
export function sensitiveValueShape(value: string): boolean {
  return (
    CREDENTIAL_URL.test(value) ||
    value.includes('-----BEGIN ') ||
    KEY_VALUE.test(value) ||
    QUERY_CREDENTIAL.test(value) ||
    TOKEN_SHAPE.test(value) ||
    WEBHOOK_URL.test(value)
  );
}

function configShaped(value: string): boolean {
  if (BOOL.test(value) || NUMBER.test(value) || UUID.test(value)) return true;
  const url = URL_AUTHORITY.exec(value);
  if (url) return !(url[1] ?? '').includes('@');
  return PATH.test(value) || IMAGE_PATH.test(value) || IMAGE_TAG.test(value);
}

function shannonEntropy(value: string): number {
  const bytes = new TextEncoder().encode(value);
  const counts = new Map<number, number>();
  for (const b of bytes) counts.set(b, (counts.get(b) ?? 0) + 1);
  let h = 0;
  for (const c of counts.values()) {
    const p = c / bytes.length;
    h -= p * Math.log2(p);
  }
  return h;
}

/**
 * Whether a variable looks like a credential that belongs in the vault. A reference is never
 * flagged; a credential-shaped value always is; configuration-shaped keys and values pass;
 * then the name; last a long, random-looking value.
 */
export function isSecretLike(key: string, value: string): boolean {
  const v = value.trim();
  if (v === '' || v.includes('${')) return false;
  if (sensitiveValueShape(v)) return true;
  const upper = key.trim().toUpperCase();
  if (KEY_EXEMPT.has(upper) || upper.endsWith('_HOST') || upper.endsWith('_PORT') || upper.endsWith('_URL')) {
    return false;
  }
  if (configShaped(v)) return false;
  if (NAME_HINT.test(upper)) return true;
  if (/[ \t]/.test(v)) return false;
  return HEX.test(v) || (new TextEncoder().encode(v).length >= MIN_LENGTH && shannonEntropy(v) >= MIN_ENTROPY);
}
