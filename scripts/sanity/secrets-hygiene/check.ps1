# Copyright (c) 2026 McSparrow. All rights reserved.
# McHarbor is licensed under the McHarbor License. See LICENSE for details.
[CmdletBinding()]
param(
  [string]$Root,
  [string]$OutDir = '.results/sanity',
  [string]$Stamp,
  [int]$MaxHits = 150,
  [string[]]$Paths
)
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot '..\_lib\common.ps1')
$Root = Get-SanityRoot -Root $Root -ScriptDir $PSScriptRoot
if (-not $Stamp) { $Stamp = Get-SanityStamp }

$names = 'ENCRYPTION_KEY|MCHARBOR_SECRET|MCHARBOR_DB_DSN|MCHARBOR_BACKUP_KEY'
$assignRx = New-Object System.Text.RegularExpressions.Regex ('(?<![A-Za-z0-9_])(' + $names + ')(\s*=|\s*:\s|\s*:$)')
$k8sRx = New-Object System.Text.RegularExpressions.Regex ('name:\s*["'']?(' + $names + ')["'']?\s*$')
$dockerRunRx = New-Object System.Text.RegularExpressions.Regex ('(?:^|\s)(?:-e|--env)[\s=]+(' + $names + ')(?![A-Za-z0-9_])')
$materialRx = New-Object System.Text.RegularExpressions.Regex ('(?i)(key|secret|dsn|password|token)[A-Za-z0-9_]*\s*[:=]\s*["'']?([A-Za-z0-9+/]{43}=|[0-9a-f]{64})(?![A-Za-z0-9+/=])')

$report = New-SanityReport -Name 'secrets-hygiene' -Title 'Secrets Hygiene Sanity' -Scope 'compose, deploy/, docker/, packaging/, .github/workflows, documentation examples' -Stamp $Stamp -Root $Root
Write-SanityHeader $report

$configFiles = @()
$rootNames = @(Get-ChildItem -LiteralPath $Root -File | Where-Object { $_.Name -like 'docker-compose*.yml' -or $_.Name -eq 'ha.env.example' } | ForEach-Object { $_.Name })
$configFiles += Get-SanityFiles -Root $Root -Paths $rootNames
$configFiles += Get-SanityFiles -Root $Root -Paths @('deploy') -Include @('*.yml', '*.yaml', '*.tpl', '*.env.example', '.env.example', '*.env')
$configFiles += Get-SanityFiles -Root $Root -Paths @('docker') -Include @('Dockerfile*', '*.sh')
$configFiles += Get-SanityFiles -Root $Root -Paths @('packaging') -Include @('*.sh', '*.service', '*.env', '*.env.example')
$configFiles += Get-SanityFiles -Root $Root -Paths @('.github/workflows') -Include @('*.yml', '*.yaml')
$docFiles = @()
$docFiles += Get-SanityFiles -Root $Root -Paths @('.documentation') -Include @('*.md') -ExcludeMatch @('(^|/)CHANGELOG\.md$')
$docFiles += Get-SanityFiles -Root $Root -Paths @('README.md') -Include @('*.md')
if ($Paths) {
  $wanted = @($Paths | ForEach-Object { ($_ -replace '\\', '/') -replace '^\./', '' })
  $configFiles = @($configFiles | Where-Object { $wanted -contains $_.Rel })
  $docFiles = @($docFiles | Where-Object { $wanted -contains $_.Rel })
}

function Get-ScanLines {
  param($File, [bool]$FencedOnly)
  $lines = Get-SanityLines $File.Full
  $out = New-Object System.Collections.Generic.List[object]
  $inFence = $false
  for ($i = 0; $i -lt $lines.Length; $i++) {
    $line = $lines[$i]
    if ($FencedOnly -and $line -match '^\s*(```|~~~)') { $inFence = -not $inFence; continue }
    if ($FencedOnly -and -not $inFence) { continue }
    $out.Add([pscustomobject]@{ No = $i + 1; Text = $line })
  }
  return $out.ToArray()
}

$allowPath = Join-Path $PSScriptRoot 'allowlist.json'
$allow = @()
if (Test-Path -LiteralPath $allowPath) {
  $allow = @((Get-Content -LiteralPath $allowPath -Raw | ConvertFrom-Json).entries)
}
$allowUsed = @{}

$envHits = New-Object System.Collections.Generic.List[object]
$materialHits = New-Object System.Collections.Generic.List[object]
$scanned = 0
$targets = @($configFiles | ForEach-Object { [pscustomobject]@{ File = $_; Fenced = $false } }) +
  @($docFiles | ForEach-Object { [pscustomobject]@{ File = $_; Fenced = $true } })
foreach ($t in $targets) {
  $scanned++
  foreach ($l in (Get-ScanLines -File $t.File -FencedOnly $t.Fenced)) {
    $var = $null
    foreach ($rx in @($assignRx, $k8sRx, $dockerRunRx)) {
      $m = $rx.Match($l.Text)
      if ($m.Success) { $var = $m.Groups[1].Value; break }
    }
    if ($var) {
      $entry = $allow | Where-Object { $_.path -eq $t.File.Rel -and $_.var -eq $var } | Select-Object -First 1
      if ($entry) {
        $allowUsed[$t.File.Rel + '|' + $var] = $true
      } else {
        $envHits.Add((New-SanityHit -File $t.File.Rel -Line $l.No -Text ("{0} set as a variable: {1}" -f $var, $l.Text.Trim())))
      }
    }
    $mm = $materialRx.Match($l.Text)
    if ($mm.Success) {
      $materialHits.Add((New-SanityHit -File $t.File.Rel -Line $l.No -Text ("{0}... looks like real key material" -f $l.Text.Substring(0, [Math]::Min($l.Text.Length, $mm.Groups[2].Index)).Trim())))
    }
  }
}

$staleAllow = New-Object System.Collections.Generic.List[object]
if (-not $Paths) {
  foreach ($e in $allow) {
    if (-not $allowUsed.ContainsKey($e.path + '|' + $e.var)) {
      $staleAllow.Add((New-SanityHit -File 'scripts/sanity/secrets-hygiene/allowlist.json' -Text ("{0} in {1} no longer matches; delete the entry" -f $e.var, $e.path)))
    }
  }
}

$tracked = @()
$gitOk = $true
try {
  $tracked = @(& git -C $Root ls-files -- ':(glob)secrets/**' ':(glob)**/.encryption_key' ':(glob)**/.secret' ':(glob)**/mcharbor_master_key' ':(glob)**/mcharbor_secret' ':(glob)**/mcharbor_db_dsn' ':(glob)**/mcharbor_backup_key' ':(glob)**/postgres_password' 2>$null |
    Where-Object { $_ -and $_ -notmatch '(^|/)(\.gitkeep|README\.md)$' })
  if ($LASTEXITCODE -ne 0) { $gitOk = $false }
} catch { $gitOk = $false }

Add-SanityCheck -Report $report -Id 1 -Title 'Root secret set as an environment variable' -Hits $envHits.ToArray() -Mode strict -Severity high `
  -Remediation 'Mount the value as a Docker secret (/run/secrets/mcharbor_master_key, mcharbor_secret, mcharbor_db_dsn, mcharbor_backup_key) or point a _FILE variable at a file. A variable is in every docker inspect and in /proc/1/environ, and McHarbor warns about it at every start. If the example must keep the variable for now, add it to allowlist.json with a reason and a pointer.' `
  -Note ("{0} file(s) scanned; Markdown pages are scanned inside fenced blocks only. {1} allowlisted (file, variable) pair(s)." -f $scanned, $allow.Count) `
  -Command ('rg -n "(^|[^A-Za-z0-9_])(' + $names + ')\s*(=|:\s)" docker-compose*.yml ha.env.example deploy docker packaging .github/workflows')
Add-SanityCheck -Report $report -Id 2 -Title 'Key material that looks real in an example' -Hits $materialHits.ToArray() -Mode review -Severity high `
  -Remediation 'Use a placeholder (change-me-openssl-rand-base64-32) or a command that generates the value. A real-looking key in an example is copied into production.' `
  -Command 'rg -n "(key|secret|dsn|password|token)\w*\s*[:=]\s*([A-Za-z0-9+/]{43}=|[0-9a-f]{64})" -i'
if ($gitOk) {
  Add-SanityCheck -Report $report -Id 3 -Title 'Secret files tracked by git' -Hits @($tracked | ForEach-Object { New-SanityHit -File $_ -Text 'tracked secret file' }) -Mode strict -Severity high `
    -Remediation 'git rm --cached the file, rotate the value it held, and keep /secrets/ ignored.' `
    -Command 'git ls-files secrets/ "*.encryption_key" .secret'
} else {
  Add-SanityCheck -Report $report -Id 3 -Title 'Secret files tracked by git' -Skipped -SkipReason 'git is not available or the root is not a work tree'
}
Add-SanityCheck -Report $report -Id 4 -Title 'Stale allowlist entries' -Hits $staleAllow.ToArray() -Mode strict -Severity medium `
  -Remediation 'The allowlist only shrinks: delete an entry once its file no longer sets the variable.' `
  -Command 'scripts/sanity/secrets-hygiene/allowlist.json'

Add-SanityNote -Report $report -Text 'Root-secret sourcing order and the deprecation warning: .documentation/getting-started/deployment/docker-secrets/README.md.'

$summary = Complete-SanityCheck -Report $report -OutDir $OutDir -MaxHits $MaxHits
$summary
if ($summary.Status -eq 'fail') { exit 1 } else { exit 0 }
