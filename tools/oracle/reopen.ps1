# Opens each round-tripped corpus workbook exported by `oracle export` in
# desktop Excel to verify zero repair/corruption. Run from Linux via reopen.sh.
param()

$ErrorActionPreference = 'Stop'

$repoRoot = Split-Path (Split-Path $PSScriptRoot -Parent) -Parent
$exportDir = Join-Path (Join-Path $repoRoot '.oracle-tmp') 'exported'
$resultsPath = Join-Path (Join-Path $repoRoot '.oracle-tmp') 'reopen-results.json'

$excel = $null
$results = @()
$fatal = $null
$ver = ''
$build = ''
$files = Get-ChildItem -Path $exportDir -Filter '*.xlsx' | Sort-Object Name
$localDir = Join-Path $env:TEMP 'calc-oracle-reopen'
New-Item -ItemType Directory -Force -Path $localDir | Out-Null

try {
    $excel = New-Object -ComObject Excel.Application
    $excel.Visible = $false
    $excel.DisplayAlerts = $false
    $excel.AskToUpdateLinks = $false
    $ver = [string]$excel.Version
    $build = [string]$excel.Build

    foreach ($f in $files) {
        $wb = $null
        try {
            $local = Join-Path $localDir $f.Name
            Copy-Item -LiteralPath $f.FullName -Destination $local -Force
            $wb = $excel.Workbooks.Open($local)
            $results += [pscustomobject]@{
                file       = [string]$f.Name
                ok         = $true
                worksheets = [int]$wb.Worksheets.Count
                charts     = [int]$wb.Charts.Count
                error      = ''
            }
            $wb.Close($false) | Out-Null
            [System.Runtime.InteropServices.Marshal]::ReleaseComObject($wb) | Out-Null
            Remove-Item -LiteralPath $local -Force -ErrorAction SilentlyContinue
        } catch {
            $msg = $_.Exception.Message
            if ($null -ne $wb) {
                try { $wb.Close($false) } catch { }
                try { [System.Runtime.InteropServices.Marshal]::ReleaseComObject($wb) | Out-Null } catch { }
            }
            try { Remove-Item -LiteralPath $local -Force -ErrorAction SilentlyContinue } catch { }
            $results += [pscustomobject]@{
                file       = [string]$f.Name
                ok         = $false
                worksheets = 0
                charts     = 0
                error      = $msg
            }
        }
    }
} catch {
    $fatal = $_.Exception.Message
} finally {
    if ($null -ne $excel) {
        try { $excel.Quit() } catch { }
        try { [System.Runtime.InteropServices.Marshal]::ReleaseComObject($excel) | Out-Null } catch { }
    }
}

$outObj = [ordered]@{
    oracle = [ordered]@{
        excelVersion = $ver
        excelBuild   = $build
    }
    results = @($results)
}
if ($null -ne $fatal) { $outObj['error'] = $fatal }
$json = $outObj | ConvertTo-Json -Depth 6
[System.IO.File]::WriteAllText($resultsPath, $json, [System.Text.UTF8Encoding]::new($false))
