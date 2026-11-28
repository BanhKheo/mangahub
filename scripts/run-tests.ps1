<#
.SYNOPSIS
  Runs every MangaHub test and writes a PASS/FAIL report: go vet, all Go tests
  (unit, gRPC, end-to-end and the numbered acceptance cases) and the CLI smoke test.

.EXAMPLE
  powershell -ExecutionPolicy Bypass -File scripts\run-tests.ps1
  powershell -ExecutionPolicy Bypass -File scripts\run-tests.ps1 -SkipCli
  powershell -ExecutionPolicy Bypass -File scripts\run-tests.ps1 -Run 'Acceptance/TC-TCP'
#>
param(
    [switch]$SkipCli,                    # only the Go tests
    [string]$Run = '',                   # passed to go test -run, e.g. 'AcceptanceUDP' or 'Acceptance/TC-AUTH-0[1-5]'
    [string]$Report = 'test-report.txt'  # written in the project folder
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
$lines = New-Object System.Collections.ArrayList
function Say([string]$text, [string]$color = 'Gray') {
    Write-Host $text -ForegroundColor $color
    [void]$lines.Add($text)
}

try {
    Say ("MangaHub test run  {0}  ({1})" -f (Get-Date -Format 'yyyy-MM-dd HH:mm:ss'), (go version))
    Say ''

    # ---- go vet ----
    Say '== go vet ./...'
    $ErrorActionPreference = 'Continue'
    $vet = go vet ./... 2>&1 | ForEach-Object { "$_" }
    $vetOk = ($LASTEXITCODE -eq 0)
    $ErrorActionPreference = 'Stop'
    if ($vetOk) { Say '[PASS] go vet' 'Green' } else { Say '[FAIL] go vet' 'Red'; $vet | ForEach-Object { Say "   $_" } }
    Say ''

    # ---- go test ----
    Say '== go test ./...  (about 30 seconds)'
    $goArgs = @('test', '-count=1', '-json')
    if ($Run) { $goArgs += @('-run', $Run) }
    $goArgs += './...'
    $ErrorActionPreference = 'Continue'
    $events = & go @goArgs 2>&1 | ForEach-Object { "$_" }
    $ErrorActionPreference = 'Stop'

    $results = New-Object System.Collections.ArrayList
    $output = @{}
    $buildErrors = New-Object System.Collections.ArrayList
    foreach ($l in $events) {
        if (-not $l.StartsWith('{')) { [void]$buildErrors.Add($l); continue }
        $e = $l | ConvertFrom-Json
        if (-not $e.Test) {
            if ($e.Action -eq 'output' -and $e.Output -match 'FAIL|cannot|error') { [void]$buildErrors.Add($e.Output.TrimEnd()) }
            continue
        }
        $key = "$($e.Package)|$($e.Test)"
        if ($e.Action -eq 'output') {
            if (-not $output.ContainsKey($key)) { $output[$key] = New-Object System.Collections.ArrayList }
            [void]$output[$key].Add($e.Output.TrimEnd())
        } elseif ($e.Action -in 'pass', 'fail', 'skip') {
            [void]$results.Add([pscustomobject]@{ Package = ($e.Package -replace '^mangahub/', ''); Test = $e.Test; Key = $key; Result = $e.Action.ToUpper() })
        }
    }

    # Show subtests (the numbered cases) and tests without subtests; skip parents.
    $parents = @{}
    foreach ($r in $results) { if ($r.Test -match '^(.+)/') { $parents["$($r.Package)|$($Matches[1])"] = $true } }
    $shown = @($results | Where-Object { -not $parents.ContainsKey("$($_.Package)|$($_.Test)") } | Sort-Object Package, Test)
    $pkg = ''
    foreach ($r in $shown) {
        if ($r.Package -ne $pkg) { $pkg = $r.Package; Say "  [$pkg]" 'Cyan' }
        $name = ($r.Test -replace '^Test', '') -replace '_', ' '
        if ($name -match '/(.+)$') { $name = $Matches[1] }
        $color = switch ($r.Result) { 'PASS' { 'Green' } 'FAIL' { 'Red' } default { 'Yellow' } }
        Say ("  [{0}] {1}" -f $r.Result, $name) $color
        if ($r.Result -eq 'FAIL' -and $output.ContainsKey($r.Key)) {
            $output[$r.Key] | Where-Object { $_ -notmatch '^\s*(=== RUN|--- FAIL|=== PAUSE|=== CONT)' -and $_.Trim() } |
                Select-Object -First 15 | ForEach-Object { Say "         $_" 'DarkRed' }
        }
    }
    $goPass = @($shown | Where-Object Result -eq 'PASS').Count
    $goFail = @($shown | Where-Object Result -eq 'FAIL').Count
    $goSkip = @($shown | Where-Object Result -eq 'SKIP').Count
    $failedPkgs = @($results | Where-Object { $_.Result -eq 'FAIL' }).Count
    if ($shown.Count -eq 0 -and $buildErrors.Count -gt 0) {
        Say '  The tests did not build:' 'Red'
        $buildErrors | Select-Object -First 30 | ForEach-Object { Say "   $_" 'Red' }
        $goFail++
    }
    Say ("Go tests: {0} passed, {1} failed, {2} skipped" -f $goPass, $goFail, $goSkip) $(if ($goFail -eq 0 -and $failedPkgs -eq 0) { 'Green' } else { 'Red' })
    Say ''

    # ---- CLI smoke test, in its own PowerShell so its settings stay there ----
    $cliOk = $true
    if (-not $SkipCli) {
        Say '== CLI smoke test (builds the binaries and starts the servers on spare ports)'
        $ErrorActionPreference = 'Continue'
        powershell -NoProfile -ExecutionPolicy Bypass -File (Join-Path $PSScriptRoot 'cli-smoke-test.ps1') 2>&1 |
            ForEach-Object { "$_" } | ForEach-Object {
                $c = if ($_ -match '^\[PASS\]') { 'Green' } elseif ($_ -match '^\[FAIL\]') { 'Red' } else { 'Gray' }
                Say $_ $c
            }
        $cliOk = ($LASTEXITCODE -eq 0)
        $ErrorActionPreference = 'Stop'
        Say ''
    }

    $allOk = $vetOk -and ($goFail -eq 0) -and ($failedPkgs -eq 0) -and $cliOk
    if ($allOk) { Say 'OVERALL: ALL TESTS PASSED' 'Green' } else { Say 'OVERALL: SOME TESTS FAILED (see above)' 'Red' }
}
finally {
    $lines | Set-Content -Path (Join-Path $root $Report) -Encoding utf8
    Pop-Location
}
Write-Host "Report written to $Report"
if (-not $allOk) { exit 1 }
exit 0
