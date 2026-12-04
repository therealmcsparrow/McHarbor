// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, mkdirSync, writeFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

import { check as checkGo, clearArchCache } from '../rules/go-patterns.mjs';
import { check as checkTs, sharedModuleImport } from '../rules/ts-patterns.mjs';
import { ratchetFindings, runChecks } from '../gate-touched.mjs';
import { burnDownLine } from '../session-start.mjs';
import { compare, lowerBaseline, layerViolations, layerFor, parseLayerSidecar, moduleOfSpecifier } from '../../sanity/modularity/coupling-ratchet.mjs';

const MOD = 'github.com/therealmcsparrow/mcharbor';

function rules(findings) {
  return findings.map((f) => f.rule);
}

/** severityOf returns the severity of the one finding a rule raised, so a flip from warn to error is a test failure. */
function severityOf(findings, rule) {
  const hit = findings.filter((f) => f.rule === rule);
  assert.ok(hit.length > 0, 'no ' + rule + ' finding');
  return [...new Set(hit.map((f) => f.severity))];
}

function goFile(rel, body) {
  return { path: `src/backend/${rel}`, text: body, changedLines: 'all' };
}

function archRoot({ sidecar = '', index = null } = {}) {
  const root = mkdtempSync(join(tmpdir(), 'arch-rules-'));
  mkdirSync(join(root, 'src', 'backend', 'api'), { recursive: true });
  writeFileSync(join(root, 'src', 'backend', 'api', 'layers_baseline.txt'), sidecar);
  if (index) {
    mkdirSync(join(root, '.results', 'arch'), { recursive: true });
    writeFileSync(join(root, '.results', 'arch', 'index.json'), JSON.stringify(index));
  }
  clearArchCache();
  return root;
}

/* ─── go-patterns: arch/core-imports-module ──────────────────────── */

test('arch/core-imports-module: fires when a core file imports a feature module', () => {
  const f = goFile('core/rbac/x.go', `package rbac\n\nimport "${MOD}/modules/stacks"\n`);
  assert.deepEqual(severityOf(checkGo(f), 'arch/core-imports-module'), ['error']);
});

test('arch/core-imports-module: silent when a module imports core', () => {
  const f = goFile('modules/stacks/x.go', `package stacks\n\nimport "${MOD}/core/rbac"\n`);
  assert.ok(!rules(checkGo(f)).includes('arch/core-imports-module'));
});

/* ─── go-patterns: arch/service-locator ──────────────────────────── */

test('arch/service-locator: fires on a new LookupService call', () => {
  const f = goFile('modules/gitops/routes.go', 'package gitops\n\nfunc f() {\n\tsvc, ok := app.LookupService("stacks")\n\t_ = svc\n\t_ = ok\n}\n');
  assert.deepEqual(severityOf(checkGo(f), 'arch/service-locator'), ['error']);
});

test('arch/service-locator: silent on the method definition and in a test file', () => {
  const def = goFile('core/router/app.go', 'package router\n\nfunc (a *AppDeps) LookupService(name string) (any, bool) {\n\treturn nil, false\n}\n');
  assert.ok(!rules(checkGo(def)).includes('arch/service-locator'));
  const tst = goFile('modules/health/handler_test.go', 'package health\n\nfunc g() { app.RegisterService("cluster", nil) }\n');
  assert.ok(!rules(checkGo(tst)).includes('arch/service-locator'));
});

/* ─── go-patterns: arch/appdeps-field ────────────────────────────── */

test('arch/appdeps-field: fires on a field line inside the AppDeps struct', () => {
  const f = { ...goFile('core/router/app.go', 'package router\n\ntype AppDeps struct {\n\tDB *sql.DB\n\tNewHook func()\n}\n'), changedLines: new Set([5]) };
  assert.deepEqual(severityOf(checkGo(f), 'arch/appdeps-field'), ['error']);
});

test('arch/appdeps-field: silent on a field of another struct in the same file', () => {
  const f = { ...goFile('core/router/app.go', 'package router\n\ntype AppDeps struct {\n\tDB *sql.DB\n}\n\ntype Other struct {\n\tX int\n}\n'), changedLines: new Set([8]) };
  assert.ok(!rules(checkGo(f)).includes('arch/appdeps-field'));
});

const APPDEPS = 'package router\n\ntype AppDeps struct {\n\tDB       *sql.DB\n\t// FirstRun guards the first-run routes.\n\tFirstRun *Gate\n\tLogger   *slog.Logger\n}\n';

test('arch/appdeps-field: silent when a field is removed, realigned, or a neighbour comment changes', () => {
  const at = (lines) => ({ ...goFile('core/router/app.go', APPDEPS), changedLines: new Set(lines) });
  // gofmt realigned every field, so every field line is reported as changed
  assert.ok(!rules(checkGo(at([4, 6, 7]))).includes('arch/appdeps-field'));
  // a field was removed: the surrounding context lines are the changed ones
  assert.ok(!rules(checkGo(at([4, 7]))).includes('arch/appdeps-field'));
  // only the comment above FirstRun changed
  assert.ok(!rules(checkGo(at([5]))).includes('arch/appdeps-field'));
});

test('arch/appdeps-field: still errors on a genuinely new any, interface{} or func field', () => {
  for (const decl of ['NewHook func()', 'Thing any', 'Other interface{}']) {
    const text = `package router\n\ntype AppDeps struct {\n\tDB *sql.DB\n\t${decl}\n}\n`;
    const f = { ...goFile('core/router/app.go', text), changedLines: new Set([5]) };
    assert.deepEqual(severityOf(checkGo(f), 'arch/appdeps-field'), ['error'], decl);
  }
});

/* ─── go-patterns: arch/core-setter-global ───────────────────────── */

test('arch/core-setter-global: fires on a package-level SetX in core', () => {
  const f = goFile('core/audit/node.go', 'package audit\n\nfunc SetNodeID(id string) { nodeID = id }\n');
  assert.deepEqual(severityOf(checkGo(f), 'arch/core-setter-global'), ['error']);
});

test('arch/core-setter-global: silent on a method, a ctx-taking row writer, or a module', () => {
  const method = goFile('core/audit/node.go', 'package audit\n\nfunc (l *Logger) SetNodeID(id string) {}\n');
  const ctx = goFile('core/rbac/elevatable.go', 'package rbac\n\nfunc SetElevatable(ctx context.Context, db *sql.DB) error { return nil }\n');
  const mod = goFile('modules/x/x.go', 'package x\n\nfunc SetThing(v int) {}\n');
  for (const f of [method, ctx, mod]) assert.ok(!rules(checkGo(f)).includes('arch/core-setter-global'), f.path);
});

/* ─── go-patterns: arch/upward-import ────────────────────────────── */

const SIDECAR = 'layer core/version prims\nlayer core/db infra\nlayer core/docker platform\nlayer core/nodelink platform\nlayer core/router host\nedge core/docker -> core/nodelink\n';

test('arch/upward-import: fires on an import into a higher layer that is not in the baseline', () => {
  const root = archRoot({ sidecar: SIDECAR });
  try {
    const f = { path: join(root, 'src', 'backend', 'core', 'db', 'x.go'), text: `package db\n\nimport "${MOD}/core/router"\n`, changedLines: 'all' };
    const found = checkGo(f).filter((x) => x.rule === 'arch/upward-import');
    assert.equal(found.length, 1);
    assert.equal(found[0].severity, 'warn', 'coreLayerViolations is above its target of 0, so the rule stays a warning');
    assert.match(found[0].message, /upward import core\/db \(infra\) -> core\/router \(host\)/);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test('arch/upward-import: silent on a downward import, a baselined edge, and a marked exception', () => {
  const root = archRoot({ sidecar: SIDECAR });
  try {
    const file = (rel) => join(root, 'src', 'backend', ...rel.split('/'));
    const cases = [
      { path: file('core/docker/x.go'), text: `package docker\n\nimport "${MOD}/core/db"\n` },
      { path: file('core/docker/y.go'), text: `package docker\n\nimport "${MOD}/core/nodelink"\n` },
      { path: file('core/db/z.go'), text: `package db\n\nimport "${MOD}/core/router" // layer exception: probe\n` },
    ];
    for (const c of cases) assert.ok(!rules(checkGo({ ...c, changedLines: 'all' })).includes('arch/upward-import'), c.path);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

/* ─── go-patterns: arch/plugin-linked-edit ───────────────────────── */

test('arch/plugin-linked-edit: one warning per edited plugin-linked file, from the index or core/plugin/**', () => {
  const root = archRoot({ sidecar: SIDECAR, index: { pluginLinked: { linked: ['core/response'] } } });
  try {
    const resp = { path: join(root, 'src', 'backend', 'core', 'response', 'r.go'), text: 'package response\n\nvar A = 1\nvar B = 2\n', changedLines: 'all' };
    assert.equal(checkGo(resp).filter((x) => x.rule === 'arch/plugin-linked-edit').length, 1);
    const spec = { path: join(root, 'src', 'backend', 'core', 'plugin', 'specs', 'x', 'x.go'), text: 'package x\n', changedLines: 'all' };
    assert.ok(rules(checkGo(spec)).includes('arch/plugin-linked-edit'));
    assert.deepEqual(severityOf(checkGo(spec), 'arch/plugin-linked-edit'), ['warn']);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test('arch/plugin-linked-edit: silent on a package no plugin links, and on a _test.go file', () => {
  const root = archRoot({ sidecar: SIDECAR, index: { pluginLinked: { linked: ['core/response'] } } });
  try {
    const free = { path: join(root, 'src', 'backend', 'core', 'cronspec', 'c.go'), text: 'package cronspec\n', changedLines: 'all' };
    const tst = { path: join(root, 'src', 'backend', 'core', 'response', 'r_test.go'), text: 'package response\n', changedLines: 'all' };
    for (const f of [free, tst]) assert.ok(!rules(checkGo(f)).includes('arch/plugin-linked-edit'), f.path);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

/* ─── ts-patterns: arch/shared-imports-module ────────────────────── */

test('arch/shared-imports-module: fires on @modules, @/modules and a relative path into modules/ from shared code', () => {
  const text = [
    "import { A } from '@modules/dashboard/a';",
    "import { B } from '@/modules/settings/b';",
    "import { C } from '../../modules/dashboard/widgets/i18n-loader';",
  ].join('\n');
  const findings = checkTs({ path: 'src/frontend/core/i18n/i18n.ts', text, changedLines: 'all' }).filter((f) => f.rule === 'arch/shared-imports-module');
  assert.equal(findings.length, 3);
  assert.deepEqual([...new Set(findings.map((f) => f.severity))], ['error']);
});

test('arch/shared-imports-module: silent in the router composition root, a module, a test, and on a sibling import', () => {
  const imp = "import { A } from '@modules/dashboard/a';\n";
  for (const path of ['src/frontend/core/router.tsx', 'src/frontend/core/router/lazyPages.ts', 'src/frontend/modules/dashboard/x.ts', 'src/frontend/resources/components/X.test.tsx']) {
    assert.ok(!rules(checkTs({ path, text: imp, changedLines: 'all' })).includes('arch/shared-imports-module'), path);
  }
  const sib = "import { B } from '../hooks/useB';\n";
  assert.ok(!rules(checkTs({ path: 'src/frontend/resources/components/A.tsx', text: sib, changedLines: 'all' })).includes('arch/shared-imports-module'));
  assert.equal(sharedModuleImport('../../modules', 'src/frontend/core/i18n/i18n.ts'), null);
  assert.equal(sharedModuleImport('../../modules/dashboard/x', 'Z:\\r\\src\\frontend\\core\\i18n\\i18n.ts'), 'dashboard');
});

/* ─── ratchet ────────────────────────────────────────────────────── */

test('ratchet: compare flags a metric above its ceiling and never one at or below it', () => {
  const measured = { metrics: { lookupServiceSites: { value: 33, files: [] }, coreSetterGlobals: { value: 10, files: [] }, modulesWithMigrations: { value: 0, files: [] } } };
  const rows = compare(measured, { metrics: { lookupServiceSites: 32, coreSetterGlobals: 11, modulesWithMigrations: 1 } }, null);
  const over = rows.filter((r) => r.over).map((r) => r.id);
  assert.deepEqual(over.sort(), ['lookupServiceSites', 'modulesWithMigrations']);
});

test('ratchet: lowerBaseline only lowers (raises for up-is-good metrics)', () => {
  const measured = { metrics: { lookupServiceSites: { value: 40 }, coreSetterGlobals: { value: 3 }, modulesWithMigrations: { value: 2 } } };
  const next = lowerBaseline({ metrics: { lookupServiceSites: 32, coreSetterGlobals: 11, modulesWithMigrations: 0 } }, measured);
  assert.equal(next.metrics.lookupServiceSites, 32);
  assert.equal(next.metrics.coreSetterGlobals, 3);
  assert.equal(next.metrics.modulesWithMigrations, 2);
});

test('ratchet: layer rules agree with layers_test.go (up always, sideways in platform/host, family exempt)', () => {
  const side = parseLayerSidecar('layer core/a prims\nlayer core/b infra\nlayer core/c platform\nlayer core/d platform\nlayer core/e host\n');
  const pkgs = [
    { path: 'core/b', imports: ['core/a', 'core/c'] },
    { path: 'core/c', imports: ['core/b', 'core/d'] },
    { path: 'core/e/sub', imports: ['core/e', 'core/c'] },
  ];
  const got = layerViolations(pkgs, (p) => layerFor(side, p)).map((e) => `${e.kind} ${e.from} -> ${e.to}`);
  assert.deepEqual(got, ['upward core/b -> core/c', 'sideways core/c -> core/d']);
});

test('ratchet: moduleOfSpecifier resolves aliases and relative paths into modules/ only', () => {
  const fe = join('Z:', 'r', 'src', 'frontend');
  const from = join(fe, 'core', 'i18n', 'i18n.ts');
  assert.equal(moduleOfSpecifier('../../modules/dashboard/x', from, fe), 'dashboard');
  assert.equal(moduleOfSpecifier('@/modules/settings/y', from, fe), 'settings');
  assert.equal(moduleOfSpecifier('../../resources/z', from, fe), null);
  assert.equal(moduleOfSpecifier('react', from, fe), null);
});

/* ─── gate: ratchetFindings ──────────────────────────────────────── */

test('gate ratchet: an over-ceiling forbidden-now metric on a touched file is an error on its line', () => {
  const abs = join('Z:', 'r', 'src', 'backend', 'modules', 'x', 'routes.go');
  const stdout = JSON.stringify({
    rows: [{ id: 'lookupServiceSites', label: 'LookupService', value: 33, ceiling: 32, over: true, files: [{ file: 'src/backend/modules/x/routes.go', line: 7 }] }],
  });
  const f = ratchetFindings(stdout, 'Z:/r', [{ abs, rel: 'src/backend/modules/x/routes.go' }]);
  assert.equal(f.length, 1);
  assert.equal(f[0].severity, 'error');
  assert.equal(f[0].line, 7);
  assert.equal(f[0].rule, 'arch/ratchet-lookupServiceSites');
});

test('gate ratchet: a metric at its ceiling, an untouched contributor, or a grows-with-modules metric never blocks', () => {
  const abs = join('Z:', 'r', 'src', 'backend', 'main.go');
  const touched = [{ abs, rel: 'src/backend/main.go' }];
  const stdout = JSON.stringify({
    rows: [
      { id: 'lookupServiceSites', value: 32, ceiling: 32, over: false, files: [{ file: 'src/backend/main.go', line: 3 }] },
      { id: 'coreSetterGlobals', value: 12, ceiling: 11, over: true, files: [{ file: 'src/backend/core/a/a.go', line: 1 }] },
      { id: 'mountCalls', value: 84, ceiling: 83, over: true, files: [{ file: 'src/backend/main.go', line: 9 }] },
    ],
  });
  const f = ratchetFindings(stdout, 'Z:/r', touched);
  assert.equal(f.length, 1);
  assert.equal(f[0].severity, 'warn');
});

test('gate ratchet: a package-level contributor maps to a touched Go file in that package', () => {
  const abs = join('Z:', 'r', 'src', 'backend', 'core', 'db', 'x.go');
  const stdout = JSON.stringify({ rows: [{ id: 'coreLayerViolations', value: 10, ceiling: 9, over: true, files: [{ file: 'src/backend/core/db', line: null }] }] });
  const f = ratchetFindings(stdout, 'Z:/r', [{ abs, rel: 'src/backend/core/db/x.go' }]);
  assert.equal(f.length, 1);
  assert.equal(f[0].fileLevel, true);
  assert.equal(f[0].severity, 'error');
});

/* ─── session-start burn-down line ───────────────────────────────── */

test('session-start: burnDownLine prints the phase and numbers, and names an over-ceiling metric', () => {
  const line = burnDownLine({ phase: 0, generatedAt: '2026-12-03T14:00:00Z', metrics: { lookupServiceSites: { value: 30, delta: -2 }, coreSetterGlobals: { value: 12, over: true } } });
  assert.match(line, /^modular-core: phase 0/);
  assert.match(line, /LookupService 30 \(-2\)/);
  assert.match(line, /OVER CEILING: coreSetterGlobals/);
});

test('session-start: burnDownLine is null without an index', () => {
  assert.equal(burnDownLine(null), null);
});

test('gate runChecks: runs the ratchet for a backend/frontend file, with --no-go unless core/ was touched', async () => {
  const root = mkdtempSync(join(tmpdir(), 'arch-gate-'));
  try {
    mkdirSync(join(root, '.results', 'hooks'), { recursive: true });
    mkdirSync(join(root, 'scripts', 'sanity', 'modularity'), { recursive: true });
    writeFileSync(join(root, 'scripts', 'sanity', 'modularity', 'coupling-ratchet.mjs'), '');
    mkdirSync(join(root, 'src', 'backend', 'modules', 'a'), { recursive: true });
    const file = join(root, 'src', 'backend', 'modules', 'a', 'routes.go');
    writeFileSync(file, 'package a\n\nfunc f() { app.LookupService("x") }\n');
    const calls = [];
    const runner = async (spec) => {
      calls.push(spec);
      if (spec.label === 'arch-ratchet') {
        const rows = [{ id: 'lookupServiceSites', label: 'LookupService', value: 33, ceiling: 32, over: true, files: [{ file: 'src/backend/modules/a/routes.go', line: 3 }] }];
        return { code: 1, stdout: JSON.stringify({ rows }), stderr: '', missing: false, timedOut: false };
      }
      return { code: null, stdout: '', stderr: '', missing: true, timedOut: false };
    };
    const result = await runChecks({ root, files: [file], runner, deadline: Date.now() + 10_000, sessionId: 's' });
    const call = calls.find((c) => c.label === 'arch-ratchet');
    assert.ok(call, 'expected an arch-ratchet call');
    assert.ok(call.args.includes('--no-go'));
    const f = result.findings.find((x) => x.tool === 'arch-ratchet');
    assert.ok(f, JSON.stringify(result.findings));
    assert.equal(f.severity, 'error');
    assert.equal(f.line, 3);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});
