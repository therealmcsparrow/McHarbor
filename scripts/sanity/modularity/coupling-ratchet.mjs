#!/usr/bin/env node
// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.
//
// Counts every modular-core coupling metric (.claude/reference/modular-core.md, Appendix A) and fails when one
// rises above its ceiling in coupling-baseline.json. Ceilings only go down (--lower-baseline). The layer and
// core->modules checks themselves live in src/backend/api/{layers,core_no_modules}_test.go; this script reads the
// same sidecar so the numbers agree, and writes .results/arch/index.json for the mcharbor-arch MCP server.
//
//   node scripts/sanity/modularity/coupling-ratchet.mjs                    full run, writes index + report
//   node scripts/sanity/modularity/coupling-ratchet.mjs --json --no-write  machine output only (the Stop gate)
//   node scripts/sanity/modularity/coupling-ratchet.mjs --no-go            skip `go list` (layer, core->modules, plugin-linked)
//   node scripts/sanity/modularity/coupling-ratchet.mjs --fast             skip only the plugin-linked `go list -deps`
//   node scripts/sanity/modularity/coupling-ratchet.mjs --lower-baseline   lower each ceiling to today's value
import { existsSync, mkdirSync, readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, join, relative, resolve } from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const HERE = dirname(fileURLToPath(import.meta.url));
export const REPO = resolve(HERE, '..', '..', '..');
const GO_MODULE = 'github.com/therealmcsparrow/mcharbor/';
const SKIP = new Set(['node_modules', 'dist', 'build', 'coverage', 'vendor', '.vite', 'locales', 'playwright-report', 'test-results']);
const TEST_FILE = /(?:_test\.go|\.test\.tsx?|\.spec\.tsx?)$/;
const LAYER_RANK = { prims: 0, infra: 1, platform: 2, host: 3, extension: 4 };
const SIDEWAYS_CHECKED = new Set(['platform', 'host']);

export const METRICS = [
  ['mainGoLines', '`main.go` lines', '<= 200'],
  ['mountCalls', '`X.Mount*(app` calls in `main.go`', '0'],
  ['mainSetCalls', '`.SetX(` calls in `main.go`', '<= 10'],
  ['coreSetterGlobals', 'package-level `func Set[A-Z]` in core', '0'],
  ['lookupServiceSites', '`LookupService(` call sites', '0'],
  ['registerServiceSites', '`RegisterService(` call sites', '0'],
  ['appDepsFeatureFields', '`AppDeps` fields typed `any` or `func`', '0'],
  ['bootstrapFiles', '`internal/bootstrap` non-test files', '<= 4'],
  ['permConsts', 'permission consts in `core/rbac/permissions*.go`', 'host-level only (~20)'],
  ['i18nModuleCodeFiles', 'module `codes_*.go` in `core/i18n`', '0'],
  ['coreMigrations', 'migrations in `core/db/migrations` (frozen, D1)', 'frozen'],
  ['modulesWithMigrations', 'modules with their own `migrations/`', 'every module owning tables'],
  ['coreLayerViolations', 'core upward/sideways import edges', '0 outside ports'],
  ['coreImportsModules', 'core -> modules/ or internal/bootstrap edges', '0'],
  ['feCoreToModules', 'frontend `core/**` -> `modules/**` files (router excluded)', '0'],
  ['feResourcesToModules', 'frontend `resources/**` -> `modules/**` files', '0'],
  ['routerModules', 'modules hand-imported by `core/router.tsx` + `core/router/`', '0'],
  ['routerLazyPages', 'hand-written `lazy(` pages in the router', '0'],
  ['navEntries', 'hand-listed nav entries in `sidebar-data.ts`', '0'],
  ['hostPluginSlugLiterals', 'plugin-slug literals in host code', '0'],
];
const UP_IS_GOOD = new Set(['modulesWithMigrations']);
const INFO_ONLY = new Set(['coreMigrations']);

/* ─── file helpers ───────────────────────────────────────────────── */

function read(file) {
  try {
    return readFileSync(file, 'utf8');
  } catch {
    return null;
  }
}

function walk(dir, accept, out = []) {
  let ents;
  try {
    ents = readdirSync(dir, { withFileTypes: true });
  } catch {
    return out;
  }
  for (const e of ents) {
    const full = join(dir, e.name);
    if (e.isDirectory()) {
      if (!SKIP.has(e.name) && !e.name.startsWith('.')) walk(full, accept, out);
    } else if (accept(full)) out.push(full);
  }
  return out;
}

function rel(root, file) {
  return relative(root, file).split('\\').join('/');
}

function linesOf(text) {
  return text.split(/\r?\n/);
}

function goFiles(root, sub) {
  return walk(join(root, ...sub.split('/')), (f) => f.endsWith('.go') && !f.endsWith('_test.go'));
}

function hits(root, files, re, { skipComment = /^\s*\/\// } = {}) {
  const out = [];
  for (const f of files) {
    const text = read(f);
    if (text === null) continue;
    linesOf(text).forEach((l, i) => {
      if (skipComment && skipComment.test(l)) return;
      re.lastIndex = 0;
      if (re.test(l)) out.push({ file: rel(root, f), line: i + 1, text: l.trim().slice(0, 160) });
    });
  }
  return out;
}

/** blankComments replaces TS comments with spaces so a quoted pattern in prose is not code. */
export function blankComments(text) {
  const out = text.split('');
  let i = 0;
  let quote = null;
  while (i < out.length) {
    const c = text[i];
    const next = text[i + 1];
    if (quote) {
      if (c === '\\') i += 2;
      else {
        if (c === quote || (c === '\n' && quote !== '`')) quote = null;
        i += 1;
      }
      continue;
    }
    if (c === '/' && next === '/') {
      while (i < out.length && text[i] !== '\n') out[i++] = ' ';
      continue;
    }
    if (c === '/' && next === '*') {
      const end = text.indexOf('*/', i + 2);
      const stop = end < 0 ? out.length : end + 2;
      for (; i < stop; i += 1) if (text[i] !== '\n') out[i] = ' ';
      continue;
    }
    if (c === "'" || c === '"' || c === '`') quote = c;
    i += 1;
  }
  return out.join('');
}

/* ─── frontend imports ───────────────────────────────────────────── */

const SPECIFIER = /(?:\bfrom\s*|\bimport\s*\(\s*|\bimport\s+)(['"])([^'"\n]+)\1/g;

/** moduleOfSpecifier returns the frontend module a specifier reaches, or null. */
export function moduleOfSpecifier(spec, fromFile, frontendDir) {
  const alias = /^@\/?modules\/([^/'"]+)/.exec(spec);
  if (alias) return alias[1];
  if (!spec.startsWith('.')) return null;
  const target = rel(join(frontendDir, 'modules'), resolve(dirname(fromFile), spec));
  if (target.startsWith('..') || target === '' || !target.includes('/')) return null;
  return target.split('/')[0];
}

function frontendModuleImports(root, files, frontendDir) {
  const out = [];
  for (const f of files) {
    const text = read(f);
    if (text === null) continue;
    linesOf(blankComments(text)).forEach((l, i) => {
      for (const m of l.matchAll(SPECIFIER)) {
        const mod = moduleOfSpecifier(m[2], f, frontendDir);
        if (mod) out.push({ file: rel(root, f), line: i + 1, module: mod, text: l.trim().slice(0, 160) });
      }
    });
  }
  return out;
}

/* ─── layers (mirrors src/backend/api/layers_test.go) ─────────────── */

export function parseLayerSidecar(text) {
  const layers = {};
  const edges = [];
  for (const raw of linesOf(text ?? '')) {
    const l = raw.trim();
    if (!l || l.startsWith('#')) continue;
    const f = l.split(/\s+/);
    if (f[0] === 'layer' && f.length === 3) layers[f[1]] = f[2];
    else if (f[0] === 'edge' && f.length === 4) edges.push(`${f[1]} -> ${f[3]}`);
  }
  return { layers, edges };
}

function family(pkg) {
  return `core/${pkg.slice(5).split('/')[0]}`;
}

/** layerFor resolves a package's sidecar layer, nearest ancestor first, as the Go test does. */
export function layerFor(sidecar, pkg) {
  let p = pkg;
  while (p.startsWith('core/')) {
    if (sidecar.layers[p]) return sidecar.layers[p];
    const i = p.lastIndexOf('/');
    if (i <= 4) break;
    p = p.slice(0, i);
  }
  return null;
}

/** layerViolations applies the same order the Go test does: up always, sideways in platform and host. */
export function layerViolations(pkgs, layerOf) {
  const out = new Map();
  for (const p of pkgs) {
    const from = layerOf(p.path);
    if (!from) continue;
    for (const imp of p.imports) {
      if (family(imp) === family(p.path)) continue;
      const to = layerOf(imp);
      if (!to) continue;
      let kind = null;
      if (LAYER_RANK[to] > LAYER_RANK[from]) kind = 'upward';
      else if (LAYER_RANK[to] === LAYER_RANK[from] && SIDEWAYS_CHECKED.has(from)) kind = 'sideways';
      if (kind) out.set(`${p.path} -> ${imp}`, { from: p.path, to: imp, kind, fromLayer: from, toLayer: to });
    }
  }
  return [...out.values()].sort((a, b) => `${a.from} ${a.to}`.localeCompare(`${b.from} ${b.to}`));
}

function goList(backendDir, args) {
  const res = spawnSync('go', ['list', '-e', ...args], {
    cwd: backendDir,
    encoding: 'utf8',
    env: { ...process.env, GOTOOLCHAIN: 'auto', GOWORK: 'off' },
    maxBuffer: 64 * 1024 * 1024,
    timeout: 120_000,
  });
  if (res.status !== 0) return null;
  return res.stdout;
}

function short(importPath) {
  return importPath.startsWith(GO_MODULE) ? importPath.slice(GO_MODULE.length) : importPath;
}

function coreGraph(backendDir) {
  const out = goList(backendDir, ['-f', '{{.ImportPath}}|{{join .Imports " "}}|{{join .TestImports " "}} {{join .XTestImports " "}}', './core/...']);
  if (out === null) return null;
  const pkgs = [];
  for (const line of linesOf(out.trim())) {
    const [path, imps = '', testImps = ''] = line.split('|');
    if (!path.startsWith(`${GO_MODULE}core/`)) continue;
    const mine = (s) =>
      s
        .split(/\s+/)
        .filter((x) => x.startsWith(GO_MODULE))
        .map(short);
    pkgs.push({ path: short(path), imports: mine(imps), testImports: mine(testImps) });
  }
  return pkgs;
}

function pluginLinkedPackages(root, backendDir) {
  const pluginsDir = join(root, 'src', 'plugins', 'Plugins');
  const direct = new Set();
  for (const f of walk(pluginsDir, (x) => x.endsWith('.go') && !x.endsWith('_test.go'))) {
    const text = read(f);
    if (!text) continue;
    for (const m of text.matchAll(/"(github\.com\/therealmcsparrow\/mcharbor\/(?:core|internal|modules)\/[a-z0-9_/]+)"/g)) direct.add(m[1]);
  }
  if (!direct.size) return { direct: [], linked: [] };
  const out = goList(backendDir, ['-deps', ...[...direct].sort()]);
  const linked = out === null ? [] : linesOf(out).filter((l) => l.startsWith(GO_MODULE)).map(short);
  return { direct: [...direct].map(short).sort(), linked: [...new Set(linked)].sort() };
}

function safeDirs(dir) {
  try {
    return readdirSync(dir, { withFileTypes: true })
      .filter((e) => e.isDirectory())
      .map((e) => e.name);
  } catch {
    return [];
  }
}

function serviceName(text) {
  const m = /Service\(\s*(?:"([^"]+)"|([\w.]+))/.exec(text);
  return m ? (m[1] ?? m[2]) : null;
}

/* ─── measure ────────────────────────────────────────────────────── */

export function measure({ root = REPO, go = true, pluginLinked = true } = {}) {
  const be = join(root, 'src', 'backend');
  const fe = join(root, 'src', 'frontend');
  const metrics = {};
  const set = (id, value, files = []) => {
    metrics[id] = { value, files };
  };

  const mainGo = join(be, 'main.go');
  const mainText = read(mainGo) ?? '';
  set('mainGoLines', mainText ? linesOf(mainText.replace(/\r?\n$/, '')).length : 0, [{ file: rel(root, mainGo), line: null }]);
  const mounts = hits(root, [mainGo], /\b\w+\.Mount\w*\(\s*app\b/);
  set('mountCalls', mounts.length, mounts);
  const setCalls = hits(root, [mainGo], /\.Set[A-Z]\w*\(/);
  set(
    'mainSetCalls',
    setCalls.reduce((n, h) => n + (h.text.match(/\.Set[A-Z]\w*\(/g) || []).length, 0),
    setCalls,
  );

  // A setter that takes a ctx writes a row, not a package global (rbac.SetElevatable).
  const setters = hits(root, goFiles(root, 'src/backend/core'), /^func Set[A-Z]\w*\(/).filter((h) => !/\(ctx context\.Context/.test(h.text));
  set('coreSetterGlobals', setters.length, setters);

  const backendGo = goFiles(root, 'src/backend');
  const lookups = hits(root, backendGo, /\.LookupService\(/);
  const registers = hits(root, backendGo, /\.RegisterService\(/);
  set('lookupServiceSites', lookups.length, lookups);
  set('registerServiceSites', registers.length, registers);

  const appGo = join(be, 'core', 'router', 'app.go');
  const appText = read(appGo) ?? '';
  const appFields = [];
  const block = /^type AppDeps struct \{([\s\S]*?)^\}/m.exec(appText);
  if (block) {
    const startLine = linesOf(appText.slice(0, block.index)).length;
    linesOf(block[1]).forEach((l, i) => {
      const m = /^\s+([A-Z]\w*)\s+(any|func\b|interface\{\})/.exec(l);
      if (m) appFields.push({ file: rel(root, appGo), line: startLine + i, name: m[1], text: l.trim() });
    });
  }
  set('appDepsFeatureFields', appFields.length, appFields);

  const boot = goFiles(root, 'src/backend/internal/bootstrap');
  set(
    'bootstrapFiles',
    boot.length,
    boot.map((f) => ({ file: rel(root, f), line: null })),
  );

  const permFiles = walk(join(be, 'core', 'rbac'), (f) => /[\\/]permissions[^\\/]*\.go$/.test(f) && !f.endsWith('_test.go'));
  const perms = hits(root, permFiles, /\bPerm[A-Z]\w*\s+Permission\s*=/);
  set(
    'permConsts',
    perms.length,
    perms.map(({ file, line }) => ({ file, line })),
  );

  const codes = walk(join(be, 'core', 'i18n'), (f) => /[\\/]codes_[^\\/]+\.go$/.test(f) && !f.endsWith('_test.go'));
  set(
    'i18nModuleCodeFiles',
    codes.length,
    codes.map((f) => ({ file: rel(root, f), line: null })),
  );

  let coreMig = 0;
  try {
    coreMig = readdirSync(join(be, 'core', 'db', 'migrations')).filter((n) => n.endsWith('.sql')).length;
  } catch {
    coreMig = 0;
  }
  set('coreMigrations', coreMig);
  const modsDir = join(be, 'modules');
  const withMig = [];
  for (const m of safeDirs(modsDir)) {
    const d = join(modsDir, m, 'migrations');
    if (existsSync(d) && readdirSync(d).some((n) => n.endsWith('.sql'))) withMig.push({ file: rel(root, d), line: null });
  }
  set('modulesWithMigrations', withMig.length, withMig);

  const sidecar = parseLayerSidecar(read(join(be, 'api', 'layers_baseline.txt')));
  let layers = null;
  let layerEdges = null;
  let linked = null;
  if (go) {
    const pkgs = coreGraph(be);
    if (pkgs) {
      layers = Object.fromEntries(pkgs.map((p) => [p.path, layerFor(sidecar, p.path)]));
      layerEdges = layerViolations(pkgs, (p) => layerFor(sidecar, p));
      set(
        'coreLayerViolations',
        layerEdges.length,
        layerEdges.map((e) => ({ file: `src/backend/${e.from}`, line: null, text: `${e.kind} ${e.from} -> ${e.to}` })),
      );
      const bad = [];
      for (const p of pkgs) {
        for (const imp of [...p.imports, ...p.testImports]) {
          if (imp.startsWith('modules/') || imp.startsWith('internal/bootstrap')) bad.push({ file: `src/backend/${p.path}`, line: null, text: `${p.path} -> ${imp}` });
        }
      }
      set('coreImportsModules', bad.length, bad);
    }
    if (pluginLinked) linked = pluginLinkedPackages(root, be);
  }

  const isRouter = (f) => {
    const r = rel(fe, f);
    return r === 'core/router.tsx' || r.startsWith('core/router/');
  };
  const tsAccept = (f) => /\.tsx?$/.test(f) && !TEST_FILE.test(f) && !f.endsWith('.d.ts');
  const coreHits = frontendModuleImports(root, walk(join(fe, 'core'), (f) => tsAccept(f) && !isRouter(f)), fe);
  const resHits = frontendModuleImports(root, walk(join(fe, 'resources'), tsAccept), fe);
  set('feCoreToModules', new Set(coreHits.map((h) => h.file)).size, coreHits);
  set('feResourcesToModules', new Set(resHits.map((h) => h.file)).size, resHits);

  const routerFiles = walk(join(fe, 'core'), (f) => tsAccept(f) && isRouter(f));
  const routerHits = frontendModuleImports(root, routerFiles, fe);
  set('routerModules', new Set(routerHits.map((h) => h.module)).size, routerHits);
  const lazy = hits(root, routerFiles, /\blazy\(/, { skipComment: /^\s*(?:\/\/|\*)/ });
  set('routerLazyPages', lazy.length, lazy);

  const nav = hits(root, [join(fe, 'resources', 'layout', 'sidebar-data.ts')], /\bto:\s*'\//);
  set('navEntries', nav.length, nav);

  // Exact slugs of the plugins in the tree, not the family-prefix shape: a widget id like
  // 'storage-breakdown' or a node type like 'storage-object' is not a plugin's identity.
  const slugs = safeDirs(join(root, 'src', 'plugins', 'Plugins')).filter((d) => /^[a-z0-9-]+$/.test(d));
  const slugRe = slugs.length ? new RegExp(`['"\`](?:${slugs.map((x) => x.replace(/-/g, '\-')).join('|')})['"\`]`, 'g') : null;
  const PLUGIN_SLUG = slugRe ?? /$^/g;
  const slugHits = [];
  for (const f of walk(fe, (x) => tsAccept(x) && /[\\/]src[\\/]frontend[\\/](?:core|modules|resources)[\\/]/.test(x))) {
    const text = read(f);
    if (!text) continue;
    linesOf(blankComments(text)).forEach((l, i) => {
      for (const m of l.matchAll(PLUGIN_SLUG)) slugHits.push({ file: rel(root, f), line: i + 1, text: m[0] });
    });
  }
  const hostGo = [...goFiles(root, 'src/backend/core'), ...goFiles(root, 'src/backend/modules'), ...goFiles(root, 'src/backend/internal'), mainGo].filter(
    (f) => !/[\\/]core[\\/]plugin[\\/]/.test(f),
  );
  for (const f of hostGo) {
    const text = read(f);
    if (!text) continue;
    linesOf(text).forEach((l, i) => {
      if (/^\s*\/\//.test(l)) return;
      for (const m of l.matchAll(PLUGIN_SLUG)) slugHits.push({ file: rel(root, f), line: i + 1, text: m[0] });
    });
  }
  set('hostPluginSlugLiterals', slugHits.length, slugHits);

  const capabilityKinds = [...(read(join(be, 'core', 'plugincaps', 'capabilities.go')) ?? '').matchAll(/\bKind\w+\s+Kind\s*=\s*"([^"]+)"/g)].map((m) => m[1]);

  return {
    metrics,
    sidecar,
    layers,
    layerEdges,
    pluginLinked: linked,
    services: {
      registered: registers.map((h) => ({ ...h, name: serviceName(h.text) })),
      lookedUp: lookups.map((h) => ({ ...h, name: serviceName(h.text) })),
    },
    appDepsFields: appFields,
    setters,
    capabilityKinds,
    mountLines: mounts.map((h) => ({ ...h, module: (/\b(\w+)\.Mount/.exec(h.text) || [])[1] ?? null })),
  };
}

/* ─── compare ────────────────────────────────────────────────────── */

/** compare returns, per metric, its value, ceiling, previous value and whether it broke the ratchet. */
export function compare(measured, baseline, previous) {
  const rows = [];
  for (const [id, label, target] of METRICS) {
    const m = measured.metrics[id];
    const ceiling = baseline?.metrics?.[id] ?? null;
    const prev = previous?.metrics?.[id]?.value ?? null;
    if (!m) {
      rows.push({ id, label, target, value: null, ceiling, previous: prev, delta: null, over: false, skipped: true, files: [] });
      continue;
    }
    let over = false;
    if (ceiling !== null && !INFO_ONLY.has(id)) over = UP_IS_GOOD.has(id) ? m.value < ceiling : m.value > ceiling;
    rows.push({ id, label, target, value: m.value, ceiling, previous: prev, delta: prev === null ? null : m.value - prev, over, skipped: false, files: m.files });
  }
  return rows;
}

/** lowerBaseline moves each ceiling toward today's value and never away from it. */
export function lowerBaseline(baseline, measured) {
  const next = { ...baseline, metrics: { ...(baseline?.metrics ?? {}) } };
  for (const [id] of METRICS) {
    const m = measured.metrics[id];
    if (!m) continue;
    const cur = next.metrics[id];
    if (cur === undefined || cur === null) next.metrics[id] = m.value;
    else if (UP_IS_GOOD.has(id)) next.metrics[id] = Math.max(cur, m.value);
    else if (!INFO_ONLY.has(id)) next.metrics[id] = Math.min(cur, m.value);
  }
  return next;
}

const SHORT = {
  lookupServiceSites: 'LookupService',
  coreSetterGlobals: 'core SetX',
  mountCalls: 'Mount',
  mainGoLines: 'main.go',
  coreLayerViolations: 'layer edges',
  feCoreToModules: 'core->modules(fe)',
  feResourcesToModules: 'resources->modules',
  hostPluginSlugLiterals: 'host slugs',
};

/** burnDownLine renders the one line the SessionStart hook prints. */
export function burnDownLine(index) {
  if (!index?.metrics) return null;
  const parts = [];
  for (const id of Object.keys(SHORT)) {
    const m = index.metrics[id];
    if (!m || m.value === null || m.value === undefined) continue;
    const d = m.delta ? ` (${m.delta > 0 ? '+' : ''}${m.delta})` : '';
    parts.push(`${SHORT[id]} ${m.value}${d}`);
  }
  const over = Object.entries(index.metrics)
    .filter(([, m]) => m.over)
    .map(([id]) => id);
  const when = index.generatedAt ? ` as of ${index.generatedAt.slice(0, 10)}` : '';
  return `modular-core: phase ${index.phase ?? 0}${when} · ${parts.join(' · ')}${over.length ? ` · OVER CEILING: ${over.join(', ')}` : ''}`;
}

/* ─── output ─────────────────────────────────────────────────────── */

function stamp(d = new Date()) {
  const p = (n) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}-${p(d.getHours())}${p(d.getMinutes())}`;
}

export function buildIndex(measured, rows, { phase = 0, now = new Date() } = {}) {
  return {
    generatedAt: now.toISOString(),
    phase,
    metrics: Object.fromEntries(
      rows.map((r) => [
        r.id,
        { label: r.label, target: r.target, value: r.value, ceiling: r.ceiling, previous: r.previous, delta: r.delta, over: r.over, files: r.files.slice(0, 400) },
      ]),
    ),
    layers: measured.layers,
    layerEdges: measured.layerEdges,
    layerBaselineEdges: measured.sidecar.edges,
    pluginLinked: measured.pluginLinked,
    services: measured.services,
    appDepsFields: measured.appDepsFields,
    setters: measured.setters,
    capabilityKinds: measured.capabilityKinds,
    mountLines: measured.mountLines,
  };
}

function report(rows, index) {
  const out = ['# Coupling ratchet', '', `Generated ${index.generatedAt}. Ceilings: \`scripts/sanity/modularity/coupling-baseline.json\` (only go down).`, ''];
  out.push('| Metric | Value | Ceiling | Previous | Target | Status |', '|---|---|---|---|---|---|');
  for (const r of rows) {
    const status = r.skipped ? 'skipped' : r.over ? '**OVER**' : 'ok';
    out.push(`| ${r.label} | ${r.value ?? '-'} | ${r.ceiling ?? '-'} | ${r.previous ?? '-'} | ${r.target} | ${status} |`);
  }
  for (const r of rows.filter((x) => x.over)) {
    out.push('', `## ${r.id} over ceiling`, '');
    for (const f of r.files.slice(0, 50)) out.push(`- \`${f.file}${f.line ? `:${f.line}` : ''}\` ${f.text ?? ''}`);
  }
  return `${out.join('\n')}\n`;
}

function readJson(file) {
  try {
    return JSON.parse(readFileSync(file, 'utf8'));
  } catch {
    return null;
  }
}

export function baselinePath(root = REPO) {
  return join(root, 'scripts', 'sanity', 'modularity', 'coupling-baseline.json');
}

export function indexPath(root = REPO) {
  return join(root, '.results', 'arch', 'index.json');
}

/** readIndex returns the last full run's index, or null. */
export function readIndex(root = REPO) {
  return readJson(indexPath(root));
}

function main(argv) {
  const has = (f) => argv.includes(f);
  const rootArg = argv.indexOf('--root');
  const root = rootArg >= 0 ? resolve(argv[rootArg + 1]) : REPO;
  const measured = measure({ root, go: !has('--no-go'), pluginLinked: !has('--no-go') && !has('--fast') });
  const bPath = baselinePath(root);
  let baseline = readJson(bPath);
  if (has('--lower-baseline')) {
    baseline = lowerBaseline(baseline ?? { note: 'Ceilings for coupling-ratchet.mjs. They only go down: run --lower-baseline after a burn-down.', metrics: {} }, measured);
    writeFileSync(bPath, `${JSON.stringify(baseline, null, 2)}\n`);
  }
  const iPath = indexPath(root);
  const rows = compare(measured, baseline, readJson(iPath));
  const index = buildIndex(measured, rows);
  if (!has('--no-write')) {
    mkdirSync(dirname(iPath), { recursive: true });
    writeFileSync(iPath, `${JSON.stringify(index, null, 2)}\n`);
    const sanityDir = join(root, '.results', 'sanity');
    mkdirSync(sanityDir, { recursive: true });
    writeFileSync(join(sanityDir, `${stamp()}-coupling-ratchet.md`), report(rows, index));
  }
  if (has('--json')) process.stdout.write(`${JSON.stringify({ rows })}\n`);
  else {
    for (const r of rows) process.stdout.write(`${r.over ? 'OVER' : r.skipped ? 'skip' : ' ok '}  ${String(r.value ?? '-').padStart(5)}  (ceiling ${r.ceiling ?? '-'})  ${r.id}\n`);
    const line = burnDownLine(index);
    if (line) process.stdout.write(`${line}\n`);
  }
  return rows.some((r) => r.over) ? 1 : 0;
}

const isMain = process.argv[1] && resolve(process.argv[1]) === resolve(fileURLToPath(import.meta.url));
if (isMain) process.exitCode = main(process.argv.slice(2));
