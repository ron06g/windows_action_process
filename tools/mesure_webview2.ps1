# Mesure le cout des fenetres web (WebView2) de ProcWatch.
#
# Lance une copie de l'executable avec -webselftest N : la fenetre de
# diagnostic est ouverte puis fermee N fois. Pendant ce temps, la memoire de
# ProcWatch et de ses processus WebView2 est echantillonnee, ainsi que les
# connexions TCP distantes de ces processus. Un tableau de synthese est
# affiche a la fin.
#
#   powershell -ExecutionPolicy Bypass -File tools\mesure_webview2.ps1
#   powershell -ExecutionPolicy Bypass -File tools\mesure_webview2.ps1 -Cycles 40 -Exe build\ProcWatch.exe
#
# L'executable est copie dans un dossier temporaire : son journal et sa
# configuration n'y melangent rien avec une instance deja en service.
# Les fenetres s'ouvrent sans prendre le focus.

param(
    [string]$Exe = (Join-Path $PSScriptRoot '..\build\ProcWatch.exe'),
    [int]$Cycles = 20
)

$ErrorActionPreference = 'Stop'
$work = Join-Path $env:TEMP 'procwatch-mesure'
New-Item -ItemType Directory -Force $work | Out-Null
Copy-Item -Force $Exe (Join-Path $work 'ProcWatch.exe')
Remove-Item (Join-Path $work 'ProcWatch.log*') -ErrorAction SilentlyContinue
$copy = Join-Path $work 'ProcWatch.exe'
$cfg = Join-Path $work 'config.json'

# Processus WebView2 rattaches a ProcWatch. Windows ne met pas a jour
# l'identifiant du parent quand celui-ci meurt : un processus sans rapport
# peut donc sembler descendre d'un identifiant reutilise. Ne sont retenus que
# les msedgewebview2.exe crees apres l'ancetre auquel ils se rattachent.
function Get-WebViewChildren([int]$rootId) {
    $all = Get-CimInstance Win32_Process -Property ProcessId, ParentProcessId, Name, CreationDate
    $byId = @{}
    foreach ($p in $all) { $byId[[int]$p.ProcessId] = $p }
    $root = $byId[$rootId]
    if (-not $root) { return @() }
    $result = @()
    foreach ($p in $all) {
        if ($p.Name -ne 'msedgewebview2.exe') { continue }
        $cur = $p
        for ($i = 0; $i -lt 5 -and $cur; $i++) {
            $parent = $byId[[int]$cur.ParentProcessId]
            if (-not $parent -or $parent.CreationDate -gt $cur.CreationDate) { break }
            if ([int]$parent.ProcessId -eq $rootId) { $result += [int]$p.ProcessId; break }
            $cur = $parent
        }
    }
    return $result
}

Write-Host "Mesure de $Cycles cycles (environ $([int](25 + $Cycles * 6.5)) s)..."
# Le journal etant desactive par defaut, il est force ici : l'outil lit les
# etapes de l'auto-test dans le journal.
$proc = Start-Process -FilePath $copy -ArgumentList '-allow-multiple', '-loglevel', 'info', '-webselftest', $Cycles, '-config', $cfg -PassThru
$rows = New-Object System.Collections.Generic.List[object]
$remotes = New-Object System.Collections.Generic.HashSet[string]
$deadline = (Get-Date).AddSeconds(60 + $Cycles * 10)
while (-not $proc.HasExited -and (Get-Date) -lt $deadline) {
    try { $pw = Get-Process -Id $proc.Id -ErrorAction Stop } catch { break }
    $kids = @(Get-WebViewChildren $proc.Id)
    $kidPriv = 0
    foreach ($k in $kids) {
        $kp = Get-Process -Id $k -ErrorAction SilentlyContinue
        if ($kp) { $kidPriv += $kp.PrivateMemorySize64 }
    }
    if ($kids.Count -gt 0) {
        Get-NetTCPConnection -OwningProcess $kids -ErrorAction SilentlyContinue |
            Where-Object { @('0.0.0.0', '::', '127.0.0.1', '::1') -notcontains $_.RemoteAddress } |
            ForEach-Object { [void]$remotes.Add("$($_.RemoteAddress):$($_.RemotePort)") }
    }
    $rows.Add([pscustomobject]@{ t = Get-Date; priv = $pw.PrivateMemorySize64 / 1MB; kids = $kids.Count; kidsPriv = $kidPriv / 1MB })
    Start-Sleep -Milliseconds 500
}
if (-not $proc.HasExited) { Stop-Process -Id $proc.Id -Force; Write-Warning 'Delai depasse : processus arrete.' }

# Etapes journalisees par l'auto-test.
$events = Get-Content (Join-Path $work 'ProcWatch.log') -Encoding UTF8 | Where-Object { $_ -match 'webselftest' } | ForEach-Object {
    if ($_ -match '^time=(\S+) .*etat=(?:"([^"]+)"|(\w+))') {
        $e = @{ t = [datetime]$matches[1]; etat = $(if ($matches[2]) { $matches[2] } else { $matches[3] }) }
        foreach ($k in 'cycle', 'ouverture_ms', 'go_total_mo', 'go_tas_mo') { if ($_ -match "$k=([\d\.]+)") { $e[$k] = $matches[1] } }
        [pscustomobject]$e
    }
}
function Get-Avg($from, $to, $prop) {
    $set = $rows | Where-Object { $_.t -ge $from -and $_.t -le $to }
    if ($set) { return ($set | Measure-Object $prop -Average).Average }
    return [double]::NaN
}

$init = ($events | Where-Object { $_.etat -eq 'repos initial' }).t
$final = $events | Where-Object { $_.etat -eq 'repos final' }
$opened = @($events | Where-Object { $_.etat -eq 'ouverte' })
$closed = @($events | Where-Object { $_.etat -eq 'fermee' })
# Processus arrete avant la fin : plantage, ou antivirus (Defender a deja
# bloque un binaire lance depuis le dossier temporaire, voir CLAUDE.md).
if (-not $init -or -not $final) {
    Write-Error ("Auto-test incomplet (processus arrete avant la fin ; un antivirus a-t-il bloque l'executable ?) : voir le journal dans " + $work)
}

$openPriv = ($opened | ForEach-Object { Get-Avg $_.t.AddSeconds(1) $_.t.AddSeconds(2.8) 'priv' } | Measure-Object -Average).Average
$openKids = ($opened | ForEach-Object { Get-Avg $_.t.AddSeconds(1) $_.t.AddSeconds(2.8) 'kids' } | Measure-Object -Average).Average
$openKidsPriv = ($opened | ForEach-Object { Get-Avg $_.t.AddSeconds(1) $_.t.AddSeconds(2.8) 'kidsPriv' } | Measure-Object -Average).Average
$afterKids = ($closed | ForEach-Object { Get-Avg $_.t.AddSeconds(-1.5) $_.t 'kids' } | Measure-Object -Maximum).Maximum
$ms = $opened | ForEach-Object { [int]$_.ouverture_ms }

''
'Memoire privee de ProcWatch'
'  repos initial            : {0:N1} Mo' -f (Get-Avg $init.AddSeconds(-5) $init 'priv')
'  apres la 1re fermeture   : {0:N1} Mo' -f (Get-Avg $closed[0].t.AddSeconds(-1.5) $closed[0].t 'priv')
'  repos final ({0} cycles)  : {1:N1} Mo (dont Go : {2} Mo, tas {3} Mo)' -f $Cycles, (Get-Avg $final.t.AddSeconds(-5) $final.t 'priv'), $final.go_total_mo, $final.go_tas_mo
'  fenetre ouverte          : {0:N1} Mo' -f $openPriv
'Processus WebView2'
'  fenetre ouverte          : {0:N0} processus, {1:N0} Mo prives' -f $openKids, $openKidsPriv
'  apres fermeture (max)    : {0:N0} processus' -f $afterKids
'Ouverture de la fenetre'
'  min {0} ms, moyenne {1:N0} ms, max {2} ms' -f ($ms | Measure-Object -Minimum).Minimum, ($ms | Measure-Object -Average).Average, ($ms | Measure-Object -Maximum).Maximum
'Connexions distantes des processus WebView2'
'  ' + $(if ($remotes.Count) { $remotes -join ', ' } else { 'aucune' })
''
"Journal et configuration : $work"
