// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { inChanged } from '../lib/payload.mjs';

const IGNORED_ERROR = /^\s*_,\s*_\s*=\s/;
const CHECKORIGIN_TRUE = /CheckOrigin:\s*func\([^)]*\)\s*bool\s*\{\s*return\s*true\s*\}/;
const GET_PREFIX = /func\s*\([^)]*\)\s*Get([A-Z]\w*)\s*\(/;
// Anchored to the store/tx receivers so `.Query()` on an *http.Request (every
// handler calls r.URL.Query()) never matches.
const SQL_IN_HANDLER = /\b(?:db|tx|conn|DB)\.(?:Query|QueryRow|Exec)(?:Context)?\(/;
const ERRORF_VW = /fmt\.Errorf\(\s*"[^"]*%v[^"]*"\s*,\s*([A-Za-z_]\w*)\s*\)/;
const HOST_IMPORT = /^\s*(?:import\s+)?(?:[\w.]+\s+)?"github\.com\/therealmcsparrow\/mcharbor\/([^"]+)"/;
const SERVICE_LOCATOR = /\.(LookupService|RegisterService)\(/;
const CORE_SETTER = /^func (Set[A-Z]\w*)\(/;
const LAYER_RANK = { prims: 0, infra: 1, platform: 2, host: 3, extension: 4 };

function basename(path) {
  return path.split(/[\\/]/).pop() ?? '';
}

// `*handler.go` misses handler_propose.go and similar; the glob this repo
// actually wants is "handler" anywhere in the filename.
// The remote agent answers the host over its RPC protocol, never an HTTP client;
// the host logs the agent's message and returns an i18n code, so src/agent is out of scope.
function isAgentFile(path) {
  return /(^|[\\/])src[\\/]agent[\\/]/.test(path);
}

function isHandlerFile(path) {
  return /handler/i.test(basename(path)) && !isAgentFile(path);
}

function isTestFile(path) {
  return /_test\.go$/.test(path);
}

/* ─── modular core (arch/*): blocking where the metric is at target (decision D7); upward-import and plugin-linked-edit stay warnings ─── */

/** backendRel splits a backend file path into the checkout root and its src/backend-relative path. */
export function backendRel(path) {
  const m = String(path)
    .replace(/\\/g, '/')
    .match(/^(.*?)\/?src\/backend\/(.+)$/);
  return m ? { root: m[1] || '.', rel: m[2] } : null;
}

const fileCache = new Map();
function readCached(file) {
  if (!fileCache.has(file)) {
    let text = null;
    try {
      text = readFileSync(file, 'utf8');
    } catch {
      // A checkout without the sidecar or the index simply has no layer facts.
    }
    fileCache.set(file, text);
  }
  return fileCache.get(file);
}

/** clearArchCache drops the cached sidecar and index, for tests that rewrite them. */
export function clearArchCache() {
  fileCache.clear();
}

function layerSidecar(root) {
  const text = readCached(join(root, 'src', 'backend', 'api', 'layers_baseline.txt'));
  const layers = {};
  const edges = new Set();
  for (const raw of (text ?? '').split(/\r?\n/)) {
    const f = raw.trim().split(/\s+/);
    if (f[0] === 'layer' && f.length === 3) layers[f[1]] = f[2];
    else if (f[0] === 'edge' && f.length === 4) edges.add(`${f[1]} -> ${f[3]}`);
  }
  return { layers, edges };
}

function layerOf(sidecar, pkg) {
  let p = pkg;
  while (p.startsWith('core/')) {
    if (sidecar.layers[p]) return sidecar.layers[p];
    const i = p.lastIndexOf('/');
    if (i <= 4) break;
    p = p.slice(0, i);
  }
  return null;
}

function familyOf(pkg) {
  return `core/${pkg.slice(5).split('/')[0]}`;
}

// The linked set comes from the last ratchet run (.results/arch/index.json); core/plugin/**
// is always linked, even before the first run.
function pluginLinked(root, pkg) {
  if (pkg === 'core/plugin' || pkg.startsWith('core/plugin/')) return true;
  const index = readCached(join(root, '.results', 'arch', 'index.json'));
  if (!index) return false;
  try {
    return (JSON.parse(index).pluginLinked?.linked ?? []).includes(pkg);
  } catch {
    return false;
  }
}

function archFindings({ path, lines, changedLines }) {
  const where = backendRel(path);
  if (!where || isTestFile(path)) return [];
  const { root, rel } = where;
  const pkg = rel.includes('/') ? rel.slice(0, rel.lastIndexOf('/')) : '.';
  const inCore = pkg.startsWith('core/');
  const findings = [];
  const sidecar = inCore ? layerSidecar(root) : null;
  const fromLayer = inCore ? layerOf(sidecar, pkg) : null;
  let inAppDeps = false;
  let linkedReported = false;

  lines.forEach((raw, idx) => {
    const line = idx + 1;
    if (rel === 'core/router/app.go') {
      if (/^type AppDeps struct \{/.test(raw)) inAppDeps = true;
      else if (inAppDeps && /^\}/.test(raw)) inAppDeps = false;
    }
    if (!inChanged(changedLines, line)) return;
    const code = raw.replace(/\/\/.*$/, '');

    if (inCore && !linkedReported && pluginLinked(root, pkg)) {
      linkedReported = true;
      findings.push({
        line,
        rule: 'arch/plugin-linked-edit',
        message: `${pkg} is linked by plugin .so files: any byte change here, a comment included, changes its build ID and unloads every installed plugin until all are rebuilt, republished and repaired (host-plugin-boundary.md rule 4); batch it with a planned full plugin rebuild`,
        severity: 'warn',
      });
    }

    const sl = code.match(SERVICE_LOCATOR);
    if (sl && !/^\s*func\s/.test(code)) {
      findings.push({
        line,
        rule: 'arch/service-locator',
        message: `new ${sl[1]}() call: the stringly service locator only shrinks; declare a consumer-side interface and inject it from main.go (module-boundaries.md rule 2, modular-core.md)`,
        severity: 'error',
      });
    }

    // Same definition as the ratchet's appDepsFeatureFields: only an any/func/interface{} field is a
    // feature hook; the hook cannot tell a new typed field from a realigned or context line.
    if (inAppDeps && /^\s+[A-Z]\w*\s+(any|func\b|interface\{\})/.test(code)) {
      findings.push({
        line,
        rule: 'arch/appdeps-field',
        message: 'new or changed AppDeps field: AppDeps does not grow; pass the dependency to the module that needs it, or publish a contract or hook (modular-core.md)',
        severity: 'error',
      });
    }

    if (!inCore) return;
    const setter = raw.match(CORE_SETTER);
    if (setter && !/\(ctx context\.Context/.test(raw)) {
      findings.push({
        line,
        rule: 'arch/core-setter-global',
        message: `package-level ${setter[1]}() in core: a mutable global wired from main.go; take it as a constructor option or a hook point instead (modular-core.md)`,
        severity: 'error',
      });
    }

    const imp = raw.match(HOST_IMPORT);
    if (!imp) return;
    const target = imp[1];
    if (target.startsWith('modules/') || target.startsWith('internal/bootstrap')) {
      findings.push({
        line,
        rule: 'arch/core-imports-module',
        message: `core must not import ${target}: core knows no feature; publish a contract, registry or hook the module registers into (modular-core.md; TestCoreNoModules fails on it)`,
        severity: 'error',
      });
      return;
    }
    if (!target.startsWith('core/') || !fromLayer || familyOf(target) === familyOf(pkg) || /\/\/\s*layer exception:\s*\S/.test(raw)) return;
    const toLayer = layerOf(sidecar, target);
    if (!toLayer) return;
    const up = LAYER_RANK[toLayer] > LAYER_RANK[fromLayer];
    const side = LAYER_RANK[toLayer] === LAYER_RANK[fromLayer] && (fromLayer === 'platform' || fromLayer === 'host');
    if ((up || side) && !sidecar.edges.has(`${pkg} -> ${target}`)) {
      findings.push({
        line,
        rule: 'arch/upward-import',
        message: `${up ? 'upward' : 'sideways'} import ${pkg} (${fromLayer}) -> ${target} (${toLayer}): use a port the lower package declares, or mark the import // layer exception: <reason> (TestLayers fails on it)`,
        severity: 'warn',
      });
    }
  });
  return findings;
}

/** check runs every Go pattern against the lines a tool call actually touched. */
export function check({ path, text, changedLines }) {
  const findings = [];
  const lines = text.split('\n');
  const handlerFile = isHandlerFile(path);
  const testFile = isTestFile(path);

  lines.forEach((raw, idx) => {
    const line = idx + 1;
    if (!inChanged(changedLines, line)) return;

    if (IGNORED_ERROR.test(raw)) {
      findings.push({
        line,
        rule: 'go/ignored-error',
        message: 'handle or log the error instead of discarding both return values (`_, _ =`)',
        severity: 'warn',
      });
    }

    const errorfMatch = raw.match(ERRORF_VW);
    if (errorfMatch && errorfMatch[1] === 'err') {
      findings.push({
        line,
        rule: 'go/wrap-with-w',
        message: 'use %w not %v in fmt.Errorf(...) to preserve the error chain',
        severity: 'warn',
      });
    }

    if (CHECKORIGIN_TRUE.test(raw)) {
      findings.push({
        line,
        rule: 'go/checkorigin-true',
        message: 'CheckOrigin always returning true accepts any origin — use httpx.IsAllowedWebSocketOrigin, or a // websocket origin: <reason> marker on the func line',
        severity: 'error',
      });
    }

    if (!testFile) {
      const getMatch = raw.match(GET_PREFIX);
      if (getMatch) {
        findings.push({
          line,
          rule: 'go/get-prefix',
          message: `drop the Get prefix — use ${getMatch[1]}() not Get${getMatch[1]}(), per Effective Go`,
          severity: 'warn',
        });
      }
    }

    if (handlerFile) {
      if (raw.includes('err.Error()')) {
        findings.push({
          line,
          rule: 'go/raw-err-to-client',
          message: 'never return raw err.Error() to the client — log server-side and return response.*Code(w, r, i18n.ErrX)',
          severity: 'error',
        });
      }
      if (SQL_IN_HANDLER.test(raw)) {
        findings.push({
          line,
          rule: 'go/sql-in-handler',
          message: 'no SQL in handlers — move the query into service.go',
          severity: 'error',
        });
      }
    }

    if (raw.includes('// TODO')) {
      findings.push({
        line,
        rule: 'go/todo-marker',
        message: 'use // Stub: not // TODO: for unimplemented work',
        severity: 'warn',
      });
    }
  });

  findings.push(...archFindings({ path, lines, changedLines }));
  return findings;
}
