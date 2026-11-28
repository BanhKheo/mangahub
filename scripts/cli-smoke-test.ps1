<#
.SYNOPSIS
  Drives the real mangahub.exe CLI against freshly started servers, the way a
  grader would type the commands by hand, and checks every exit code and output.

.DESCRIPTION
  Builds every program into a temporary folder, starts "mangahub server start"
  on spare ports (18080, 19090, 19091, 50052) with a throwaway database, runs
  the CLI checks and stops the servers. Your own mangahub.db and
  ~/.mangahub profiles are not touched.

.EXAMPLE
  powershell -ExecutionPolicy Bypass -File scripts\cli-smoke-test.ps1
  powershell -ExecutionPolicy Bypass -File scripts\cli-smoke-test.ps1 -KeepTemp
#>
param([switch]$KeepTemp)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$tmp = Join-Path $env:TEMP ('mangahub-cli-test-' + [guid]::NewGuid().ToString('N').Substring(0, 8))
New-Item -ItemType Directory -Force $tmp | Out-Null
$bin = Join-Path $tmp 'bin'

Write-Host "Building into $bin ..."
Push-Location $root
try {
    go build -o "$bin/" ./cmd/...
    if ($LASTEXITCODE -ne 0) { throw 'go build failed' }
} finally { Pop-Location }
$exe = Join-Path $bin 'mangahub.exe'

# Servers on spare ports with a throwaway database. The previous values are
# restored at the end so your own shell keeps its settings.
$envKeys = 'MANGAHUB_DB_PATH', 'MANGAHUB_DATA_DIR', 'MANGAHUB_GRPC_LISTEN', 'MANGAHUB_CORE_ADDR', 'MANGAHUB_HTTP_ADDR',
    'MANGAHUB_TCP_ADDR', 'MANGAHUB_UDP_ADDR', 'MANGAHUB_JWT_SECRET', 'MANGAHUB_LOG_LEVEL'
$savedEnv = @{}
foreach ($k in $envKeys) { $savedEnv[$k] = [Environment]::GetEnvironmentVariable($k, 'Process') }
$env:MANGAHUB_DB_PATH = Join-Path $tmp 'cli-test.db'
$env:MANGAHUB_DATA_DIR = Join-Path $root 'data'
$env:MANGAHUB_GRPC_LISTEN = ':50052'
$env:MANGAHUB_CORE_ADDR = 'localhost:50052'
$env:MANGAHUB_HTTP_ADDR = ':18080'
$env:MANGAHUB_TCP_ADDR = ':19090'
$env:MANGAHUB_UDP_ADDR = ':19091'
$env:MANGAHUB_JWT_SECRET = 'cli-test-secret'
$env:MANGAHUB_LOG_LEVEL = 'warn'

# One CLI profile per user, pointing at those ports (UTF-8 without BOM).
function New-Profile([string]$name) {
    $path = Join-Path $tmp "$name.json"
    $json = '{"http_url":"http://localhost:18080","grpc_addr":"localhost:50052","tcp_addr":"localhost:19090","udp_addr":"localhost:19091","device":"' + $name + '-cli"}'
    [IO.File]::WriteAllText($path, $json)
    return $path
}
$alice = New-Profile 'alice'
$admin = New-Profile 'admin'
$guest = New-Profile 'guest'

$script:results = New-Object System.Collections.ArrayList

# Check runs one CLI command and compares the exit code and output.
function Check([string]$Id, [string]$Name, [string[]]$CliArgs, [int]$ExpectExit = 0, [string]$Expect = '') {
    $ErrorActionPreference = 'Continue'
    $out = (& $exe @CliArgs 2>&1 | ForEach-Object { "$_" } | Out-String)
    $code = $LASTEXITCODE
    $ok = ($code -eq $ExpectExit) -and (($Expect -eq '') -or ($out -match $Expect))
    $label = if ($ok) { 'PASS' } else { 'FAIL' }
    $color = if ($ok) { 'Green' } else { 'Red' }
    Write-Host ("[{0}] {1} {2}" -f $label, $Id, $Name) -ForegroundColor $color
    if (-not $ok) {
        Write-Host ("       command : mangahub {0}" -f ($CliArgs -join ' '))
        Write-Host ("       expected: exit {0}{1}" -f $ExpectExit, $(if ($Expect) { ", output matching /$Expect/" } else { '' }))
        Write-Host ("       got     : exit {0}" -f $code)
        ($out.Trim() -split "`n" | Select-Object -First 12) | ForEach-Object { Write-Host "         | $_" }
    }
    [void]$script:results.Add([pscustomobject]@{ Id = $Id; Name = $Name; Result = $label })
}

$server = $null
try {
    Write-Host 'Starting servers ...'
    $server = Start-Process -FilePath $exe -ArgumentList 'server', 'start' -PassThru -WindowStyle Hidden `
        -RedirectStandardOutput (Join-Path $tmp 'server.out') -RedirectStandardError (Join-Path $tmp 'server.err')

    # Ready means every port answers AND the HTTP API reaches the gRPC core:
    # right after start the API may still be waiting to retry the core.
    $ready = $false
    for ($i = 0; $i -lt 60 -and -not $ready; $i++) {
        Start-Sleep -Milliseconds 500
        if ($server.HasExited) { break }
        $ErrorActionPreference = 'Continue'
        $status = (& $exe --config $alice server status 2>&1 | ForEach-Object { "$_" } | Out-String)
        $ErrorActionPreference = 'Stop'
        try {
            $health = Invoke-RestMethod -Uri 'http://localhost:18080/health' -TimeoutSec 2
            $ready = ($status -match 'all services reachable') -and ($health.core -eq 'ok')
        } catch { $ready = $false }
    }
    if (-not $ready) {
        Write-Host 'Servers did not come up. Server log:' -ForegroundColor Red
        Get-Content (Join-Path $tmp 'server.err') -ErrorAction SilentlyContinue | Select-Object -Last 30
        exit 1
    }
    Write-Host ''

    # ---- general ----
    Check 'CLI-01' 'version'                               @('version') 0 'mangahub 1\.'
    Check 'CLI-02' 'server status: all five services up'   @('--config', $alice, 'server', 'status') 0 'all services reachable'
    Check 'CLI-03' 'help lists the commands'               @('help') 0 'library'

    # ---- auth (HTTP) ----
    Check 'CLI-04' 'register alice'                        @('--config', $alice, 'auth', 'register', '--username', 'alice', '--email', 'alice@example.com', '--password', 'secret123') 0 'Account created'
    Check 'CLI-05' 'register alice again fails'            @('--config', $guest, 'auth', 'register', '--username', 'alice', '--password', 'secret123') 1 'already'
    Check 'CLI-06' 'register with a bad username fails'    @('--config', $guest, 'auth', 'register', '--username', 'x', '--password', 'secret123') 1 'username'
    Check 'CLI-07' 'register with a weak password fails'   @('--config', $guest, 'auth', 'register', '--username', 'weakling', '--password', 'abc') 1 'password'
    Check 'CLI-08' 'login with a wrong password fails'     @('--config', $guest, 'auth', 'login', '--username', 'alice', '--password', 'wrong-pass1') 1 ''
    Check 'CLI-09' 'login alice'                           @('--config', $alice, 'auth', 'login', '--username', 'alice', '--password', 'secret123') 0 ''
    Check 'CLI-10' 'auth status shows the user'            @('--config', $alice, 'auth', 'status') 0 'alice'
    Check 'CLI-11' 'commands need a login'                 @('--config', $guest, 'library', 'list') 1 'not logged in'

    # ---- manga (HTTP) ----
    Check 'CLI-12' 'manga search "one piece"'              @('--config', $alice, 'manga', 'search', 'one piece') 0 'One Piece'
    Check 'CLI-13' 'manga search with no result'           @('--config', $alice, 'manga', 'search', 'zzzz-no-such-title') 0 'No manga found'
    Check 'CLI-14' 'manga list --genre shounen'            @('--config', $alice, 'manga', 'list', '--genre', 'shounen', '--limit', '5') 0 'Found'
    Check 'CLI-15' 'manga info one-piece'                  @('--config', $alice, 'manga', 'info', 'one-piece') 0 'ONE PIECE'
    Check 'CLI-16' 'manga info of an unknown id fails'     @('--config', $alice, 'manga', 'info', 'no-such-manga') 1 'not found'

    # ---- library and progress (HTTP) ----
    Check 'CLI-17' 'library add one-piece'                 @('--config', $alice, 'library', 'add', '--manga-id', 'one-piece', '--status', 'reading', '--chapter', '1095') 0 'Added One Piece'
    Check 'CLI-18' 'library add twice fails'               @('--config', $alice, 'library', 'add', '--manga-id', 'one-piece') 1 'already'
    Check 'CLI-19' 'library add unknown manga fails'       @('--config', $alice, 'library', 'add', '--manga-id', 'no-such-manga') 1 'not found'
    Check 'CLI-20' 'library add a completed series'        @('--config', $alice, 'library', 'add', '--manga-id', 'death-note', '--status', 'completed', '--rating', '9') 0 'Added Death Note'
    Check 'CLI-21' 'library list'                          @('--config', $alice, 'library', 'list') 0 'One Piece'
    Check 'CLI-22' 'progress update'                       @('--config', $alice, 'progress', 'update', '--manga-id', 'one-piece', '--chapter', '1096') 0 'Progress updated'
    Check 'CLI-23' 'progress update out of range fails'    @('--config', $alice, 'progress', 'update', '--manga-id', 'one-piece', '--chapter', '99999') 1 'out of range'
    Check 'CLI-24' 'progress going backwards needs --force' @('--config', $alice, 'progress', 'update', '--manga-id', 'one-piece', '--chapter', '10') 1 'behind'
    Check 'CLI-25' 'progress backwards with --force'       @('--config', $alice, 'progress', 'update', '--manga-id', 'one-piece', '--chapter', '1000', '--force') 0 'Progress updated'
    Check 'CLI-26' 'library update rating'                 @('--config', $alice, 'library', 'update', '--manga-id', 'one-piece', '--rating', '9') 0 'Updated One Piece'
    Check 'CLI-27' 'manga info shows my progress'          @('--config', $alice, 'manga', 'info', 'one-piece') 0 'Your status'

    # ---- TCP sync ----
    Check 'CLI-28' 'sync push over TCP'                    @('--config', $alice, 'sync', 'push', '--manga-id', 'one-piece', '--chapter', '1099') 0 'synced over TCP'
    Check 'CLI-29' 'sync push out of range fails'          @('--config', $alice, 'sync', 'push', '--manga-id', 'one-piece', '--chapter', '99999') 1 'out of range'
    Check 'CLI-30' 'sync status'                           @('--config', $alice, 'sync', 'status') 0 ''

    # ---- UDP notifications ----
    Check 'CLI-31' 'notify test round trip'                @('--config', $alice, 'notify', 'test') 0 'Received'

    # ---- WebSocket chat ----
    Check 'CLI-32' 'chat send'                             @('--config', $alice, 'chat', 'send', 'hello from the CLI test') 0 'Sent to'
    Check 'CLI-33' 'chat history has the message'          @('--config', $alice, 'chat', 'history') 0 'hello from the CLI test'
    Check 'CLI-34' 'chat send to a manga room'             @('--config', $alice, 'chat', 'send', 'great chapter', '--manga-id', 'one-piece') 0 'Sent to'
    Check 'CLI-35' 'chat send to an unknown room fails'    @('--config', $alice, 'chat', 'send', 'hi', '--manga-id', 'no-such-manga') 1 ''

    # ---- gRPC ----
    Check 'CLI-36' 'grpc manga get'                        @('--config', $alice, 'grpc', 'manga', 'get', '--id', 'one-piece') 0 'GetManga via gRPC'
    Check 'CLI-37' 'grpc manga search'                     @('--config', $alice, 'grpc', 'manga', 'search', '--query', 'oda') 0 'SearchManga via gRPC'
    Check 'CLI-38' 'grpc manga get unknown id fails'       @('--config', $alice, 'grpc', 'manga', 'get', '--id', 'no-such-manga') 1 ''
    Check 'CLI-39' 'grpc progress update'                  @('--config', $alice, 'grpc', 'progress', 'update', '--manga-id', 'one-piece', '--chapter', '1100') 0 'UpdateProgress via gRPC'
    Check 'CLI-40' 'grpc library list'                     @('--config', $alice, 'grpc', 'library', 'list') 0 'one-piece|One Piece'

    # ---- admin ----
    Check 'CLI-41' 'a normal user cannot release'          @('--config', $alice, 'admin', 'release', '--manga-id', 'one-piece') 1 ''
    Check 'CLI-42' 'admin login'                           @('--config', $admin, 'auth', 'login', '--username', 'admin', '--password', 'admin123') 0 ''
    Check 'CLI-43' 'admin release one-piece'               @('--config', $admin, 'admin', 'release', '--manga-id', 'one-piece') 0 'Released One Piece'
    Check 'CLI-44' 'admin release a completed series fails' @('--config', $admin, 'admin', 'release', '--manga-id', 'death-note') 1 'completed'

    # ---- cleanup commands ----
    Check 'CLI-45' 'library remove'                        @('--config', $alice, 'library', 'remove', '--manga-id', 'death-note') 0 'Removed'
    Check 'CLI-46' 'library remove again fails'            @('--config', $alice, 'library', 'remove', '--manga-id', 'death-note') 1 ''
    Check 'CLI-47' 'auth logout'                           @('--config', $alice, 'auth', 'logout') 0 ''
    Check 'CLI-48' 'after logout commands need a login'    @('--config', $alice, 'library', 'list') 1 'not logged in'

    # ---- servers down ----
    Stop-Process -Id $server.Id -Force
    $server.WaitForExit(10000) | Out-Null
    $server = $null
    Check 'CLI-49' 'server status with servers down fails' @('--config', $alice, 'server', 'status') 1 'no service reachable'
    Check 'CLI-50' 'manga search with servers down fails clearly' @('--config', $alice, 'manga', 'search', 'one piece') 1 'cannot reach'
}
finally {
    if ($server -and -not $server.HasExited) { Stop-Process -Id $server.Id -Force -ErrorAction SilentlyContinue }
    foreach ($k in $envKeys) { [Environment]::SetEnvironmentVariable($k, $savedEnv[$k], 'Process') }
    if ($KeepTemp) {
        Write-Host "`nTemporary files kept in $tmp"
    } else {
        Start-Sleep -Milliseconds 500
        Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
    }
}

$failed = @($script:results | Where-Object { $_.Result -eq 'FAIL' })
Write-Host ''
Write-Host ("CLI smoke test: {0} passed, {1} failed, {2} total" -f ($script:results.Count - $failed.Count), $failed.Count, $script:results.Count) `
    -ForegroundColor $(if ($failed.Count -eq 0) { 'Green' } else { 'Red' })
if ($failed.Count -gt 0) { exit 1 }
exit 0
