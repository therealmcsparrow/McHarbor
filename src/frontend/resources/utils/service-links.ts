// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

export type ServiceLink = { name: string; url: string };

export type ServiceLinkOptions = {
  /** Replaces `{{host}}`; without it a templated link is dropped rather than shown broken. */
  host?: string;
};

const MAX_LINKS = 20;
const MAX_URL_LENGTH = 2048;
const MAX_NAME_LENGTH = 64;
const HOST_TOKEN = /\{\{\s*host\s*\}\}/g;
const SAFE_HOST = /^[A-Za-z0-9.-]{1,253}(:\d{1,5})?$|^\[[0-9A-Fa-f:.]{2,45}\](:\d{1,5})?$/;
const CONTROL_OR_SPACE = /[\u0000- \u007f-\u009f]/;
const NAMED_ENTRY = /^([^=:/?#\s][^=:/?#]*)=(.+)$/;
const NAMED_LABEL_PREFIX = 'mcharbor.url.';
const LIST_SPLIT = /[,\n]/;

/**
 * The host `{{host}}` stands for: the environment's public host when the operator set one, otherwise the
 * host McHarbor is opened on. A public host that fails the check a substituted host must pass is ignored.
 */
export function resolveServiceHost(publicHost: string | null | undefined, browserHost?: string): string | undefined {
  const own = publicHost?.trim();
  if (own && SAFE_HOST.test(own)) return own;
  return browserHost || undefined;
}

/** Mirrors the server's public-host check closely enough to disable Save; the server stays authoritative. */
export function isValidPublicHost(raw: string): boolean {
  const v = raw.trim();
  if (v === '') return true;
  if (!SAFE_HOST.test(v)) return false;
  const port = /:(\d{1,5})$/.exec(v)?.[1];
  if (port === undefined) return true;
  const n = Number(port);
  return n >= 1 && n <= 65535 && String(n) === port;
}

/** Returns the normalised URL, or null for anything that is not a plain http(s) link without credentials. */
export function safeServiceUrl(raw: string, opts: ServiceLinkOptions = {}): string | null {
  let candidate = raw.trim();
  if (candidate.includes('{{')) {
    if (!opts.host || !SAFE_HOST.test(opts.host)) return null;
    const host = opts.host;
    candidate = candidate.replace(HOST_TOKEN, () => host);
    if (candidate.includes('{{')) return null;
  }
  // `new URL` silently strips tabs and newlines, so the raw string is checked first.
  if (!candidate || candidate.length > MAX_URL_LENGTH || CONTROL_OR_SPACE.test(candidate)) return null;
  let parsed: URL;
  try {
    parsed = new URL(candidate);
  } catch {
    // An unparsable label value is simply not a link.
    return null;
  }
  if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') return null;
  if (!parsed.hostname || parsed.username || parsed.password) return null;
  return parsed.href;
}

function cleanName(raw: string): string {
  return raw
    .replace(/[\u0000-\u001f\u007f-\u009f]/g, '')
    .trim()
    .slice(0, MAX_NAME_LENGTH);
}

function splitEntry(entry: string): { name: string; value: string } {
  const trimmed = entry.trim();
  const m = NAMED_ENTRY.exec(trimmed);
  if (m && m[1] && m[2]) return { name: cleanName(m[1]), value: m[2] };
  return { name: '', value: trimmed };
}

/**
 * Reads service links from container labels: `mcharbor.url`, `mcharbor.urls`
 * (comma or newline separated, optional `Name=url`), `mcharbor.url.<name>`, and,
 * read-only, `homepage.href` and `x-arcane.urls`. Only http(s) survive.
 */
export function parseServiceLinks(
  labels: Record<string, string> | null | undefined,
  opts: ServiceLinkOptions = {},
): ServiceLink[] {
  if (!labels) return [];
  const out: ServiceLink[] = [];
  const seen = new Set<string>();
  const add = (title: string, value: string) => {
    if (out.length >= MAX_LINKS) return;
    const url = safeServiceUrl(value, opts);
    if (!url || seen.has(url)) return;
    seen.add(url);
    out.push({ name: title || new URL(url).hostname, url });
  };

  if (labels['mcharbor.url']) add('', labels['mcharbor.url']);
  for (const key of ['mcharbor.urls', 'x-arcane.urls']) {
    const list = labels[key];
    if (!list) continue;
    for (const part of list.split(LIST_SPLIT)) {
      if (!part.trim()) continue;
      const entry = splitEntry(part);
      add(entry.name, entry.value);
    }
  }
  for (const key of Object.keys(labels).sort()) {
    if (!key.startsWith(NAMED_LABEL_PREFIX)) continue;
    const title = cleanName(key.slice(NAMED_LABEL_PREFIX.length));
    const value = labels[key];
    if (title && value) add(title, value);
  }
  if (labels['homepage.href']) add(cleanName(labels['homepage.name'] ?? ''), labels['homepage.href']);
  return out;
}
