# Copyright (c) 2026 McSparrow. All rights reserved.
# McHarbor is licensed under the McHarbor License. See LICENSE for details.
[CmdletBinding()]
param()
$ErrorActionPreference = 'Stop'
$check = Join-Path $PSScriptRoot '..\check.ps1'
$repo = (Resolve-Path (Join-Path $PSScriptRoot '..\..\..\..')).Path
$work = Join-Path ([System.IO.Path]::GetTempPath()) ('permissions-fixture-' + [guid]::NewGuid().ToString('N'))
$failures = 0

# The check reads its key inventories (consts, catalog seed with scopes, PERM mirror) from the real
# tree; the fixture supplies the one routes.go that check 10 scans.
function New-FixtureRoot([string]$name, [string]$routesFile) {
  $rootDir = Join-Path $work $name
  foreach ($rel in @('src\backend\core\rbac\permissions.go', 'src\backend\core\rbac\catalog.go', 'src\frontend\core\auth\permissionKeys.gen.ts')) {
    $dest = Join-Path $rootDir $rel
    New-Item -ItemType Directory -Force -Path (Split-Path -Parent $dest) | Out-Null
    Copy-Item (Join-Path $repo $rel) $dest
  }
  foreach ($dir in @('src\backend\core\db\migrations', 'src\plugins', 'src\frontend\modules', 'widgets', 'nodes')) {
    New-Item -ItemType Directory -Force -Path (Join-Path $rootDir $dir) | Out-Null
  }
  $routes = Join-Path $rootDir 'src\backend\modules\example\routes.go'
  New-Item -ItemType Directory -Force -Path (Split-Path -Parent $routes) | Out-Null
  Copy-Item (Join-Path $PSScriptRoot $routesFile) $routes
  return $rootDir
}

try {
  # Want is check 10's hit count: a key gated with both RequirePermission and RequireGlobalPermission.
  foreach ($case in @(
      # r.With(usersManage, keysManage): the second argument is a global gate on api_keys.manage, which a
      # RequirePermission elsewhere contradicts. A scanner reading only .With(x) sees neither gate.
      @{ Name = 'multi-with-mixed'; File = 'multi-with-mixed.go.fixture'; Want = 1 },
      # The same, with a global-gate marker on both declarations of account-scoped keys: deliberate.
      @{ Name = 'multi-with-marked'; File = 'multi-with-marked.go.fixture'; Want = 0 },
      # A marker never hides an environment-scoped key gated both ways.
      @{ Name = 'multi-with-env-marked'; File = 'multi-with-env-marked.go.fixture'; Want = 1 })) {
    $rootDir = New-FixtureRoot $case.Name $case.File
    $out = & powershell -NoProfile -ExecutionPolicy Bypass -File $check -Root $rootDir -OutDir (Join-Path $work 'out') *>&1 | Out-String
    $m = [regex]::Match($out, '\s10\. Key gated with both[^\r\n]*?- (\d+) hit')
    $got = if ($m.Success) { [int]$m.Groups[1].Value } else { -1 }
    $verdict = if ($got -eq $case.Want) { 'ok' } else { $failures++; 'WRONG' }
    Write-Host ("{0,-22} check 10 hits {1} (want {2}) {3}" -f $case.Name, $got, $case.Want, $verdict)
  }
} finally {
  Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue
}
if ($failures -gt 0) { exit 1 }
