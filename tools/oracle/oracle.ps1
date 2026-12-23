# Evaluates formula/testdata golden cases with desktop Microsoft Excel via COM.
# Run from Linux with tools/oracle/run.sh; this script runs inside the Windows VM
# through WinApps/FreeRDP RemoteApp. Paths are relative to this script's repo.
param()

$ErrorActionPreference = 'Stop'

$repoRoot = Split-Path (Split-Path $PSScriptRoot -Parent) -Parent
$workDir = Join-Path $repoRoot '.oracle-tmp'
$manifestPath = Join-Path $workDir 'manifest.json'
$resultsPath = Join-Path $workDir 'results.json'

$logPath = Join-Path $workDir 'oracle.log'
function Write-Log([string]$msg) {
    try { Add-Content -Path $logPath -Value ("{0} {1}" -f (Get-Date).ToString('HH:mm:ss'), $msg) -Encoding UTF8 } catch { }
}
Write-Log "start repo=$repoRoot script=$PSCommandPath"
$manifestObj = $null
try {
    $manifestObj = [System.IO.File]::ReadAllText($manifestPath, [System.Text.Encoding]::UTF8) | ConvertFrom-Json
} catch {
    Write-Log "manifest load failed: $($_.Exception.Message)"
    throw
}
Write-Log "manifest fixtures=$($manifestObj.fixtures.Count)"

$excel = $null
$resultFixtures = @()
$fatal = $null
$ver = ''
$build = ''
$culture = (Get-Culture).Name
$generated = (Get-Date).ToString('yyyy-MM-dd')

try {
    $excel = New-Object -ComObject Excel.Application
    $excel.Visible = $false
    $excel.DisplayAlerts = $false
    $excel.ScreenUpdating = $false
    $excel.EnableEvents = $false
    $excel.AskToUpdateLinks = $false
    $ver = [string]$excel.Version
    $build = [string]$excel.Build
    Write-Log "excel version=$ver build=$build culture=$culture"

    foreach ($fx in $manifestObj.fixtures) {
        Write-Log "fixture $($fx.file) cases=$($fx.cases.Count)"
        $wb = $excel.Workbooks.Add()
        try {
            $ws = $wb.Worksheets.Item(1)
            try { $ws.Name = 'Sheet1' } catch { }

            $null = $fx.layout
            foreach ($l in @($fx.layout)) {
                if ($null -eq $l) { continue }
                $cell = $ws.Range([string]$l.coord)
                $kind = [string]$l.kind
                if ($kind -eq 'text') {
                    $cell.NumberFormat = '@'
                    $cell.Value2 = [string]$l.text
                } elseif ($kind -eq 'number') {
                    $cell.Value2 = [double]$l.number
                } elseif ($kind -eq 'bool') {
                    $cell.Value2 = [bool]$l.bool
                } else {
                    throw "bad layout kind '$kind' at $($l.coord)"
                }
            }

            Write-Log "layout written ($(@($fx.layout).Count) cells)"
            $evalCell = $ws.Range('ZZ100')
            $ws.Columns('ZZ').ColumnWidth = 80
            $caseResults = @()

            foreach ($c in $fx.cases) {
                $evalCell.ClearContents() | Out-Null
                $evalCell.NumberFormat = 'General'
                if ($excel.DisplayFormulas) { $excel.DisplayFormulas = $false }
                $formula = [string]$c.formula
                $setFail = $null
                try {
                    $evalCell.Formula2 = $formula
                } catch {
                    $setFail = $_.Exception.Message
                    try { $evalCell.Formula = $formula } catch { }
                }
                if ($null -ne $setFail) {
                    Write-Log ("setfail {0}: {1} numfmt={2} disp={3}" -f $c.id, $setFail, $evalCell.NumberFormat, $excel.DisplayFormulas)
                }

                $res = [ordered]@{ id = [string]$c.id; kind = 'error'; error = '' }
                if ($null -ne $setFail -and [string]$evalCell.Formula -eq '') {
                    $res.error = 'SETFAIL: ' + $setFail
                } else {
                    try {
                        $excel.CalculateFullRebuild()
                    } catch {
                        # Fall back to a normal calculate if full rebuild fails.
                        $excel.Calculate()
                    }
                    $v = $evalCell.Value2
                    $txt = [string]$evalCell.Text
                    $readFormula = [string]$evalCell.Formula
                    if ($readFormula -ne '') { $res.excelFormula = $readFormula }

                    if ($null -eq $v) {
                        if ($txt.StartsWith('#')) {
                            $res.kind = 'error'
                            $res.error = $txt.Trim()
                        } else {
                            $res.kind = 'text'
                            $res.text = ''
                        }
                    } elseif ($v -is [int] -or $v -is [long] -or $v -is [int16] -or $v -is [byte]) {
                        if ([double]$v -lt 0 -and $txt.StartsWith('#')) {
                            $res.Remove('error')
                            $res.kind = 'error'
                            $res.error = $txt.Trim()
                        } else {
                            $res.Remove('error')
                            $res.kind = 'number'
                            $res.number = [double]$v
                        }
                    } elseif ($v -is [bool]) {
                        $res.Remove('error')
                        $res.kind = 'bool'
                        $res.bool = [bool]$v
                    } elseif ($v -is [double] -or $v -is [single] -or $v -is [decimal]) {
                        $d = [double]$v
                        if ([double]::IsNaN($d) -or [double]::IsInfinity($d)) {
                            $res.kind = 'error'
                            $res.error = 'NONFINITE'
                            $res.Remove('number')
                        } else {
                            $res.Remove('error')
                            $res.kind = 'number'
                            $res.number = $d
                        }
                    } elseif ($v -is [string]) {
                        $res.Remove('error')
                        $res.kind = 'text'
                        $res.text = [string]$v
                    } else {
                        $res.Remove('error')
                        $res.kind = 'text'
                        $res.text = [string]$v
                    }
                }
                $caseResults += [pscustomobject]$res
            }
            Write-Log "cases done ($(@($caseResults).Count))"
            $resultFixtures += [pscustomobject]@{
                file = [string]$fx.file
                results = @($caseResults)
            }
            Write-Log "fixture added"
        } finally {
            try { $wb.Close($false) | Out-Null } catch { Write-Log "wb close failed: $($_.Exception.Message)" }
            try { [System.Runtime.InteropServices.Marshal]::ReleaseComObject($wb) | Out-Null } catch { Write-Log "wb release failed: $($_.Exception.Message)" }
        }
    }
} catch {
    $fatal = $_.Exception.Message
    Write-Log "fatal: $fatal"
    Write-Log ("stack: " + $_.ScriptStackTrace)
    Write-Log ("pos: " + $_.InvocationInfo.PositionMessage)
} finally {
    if ($null -ne $excel) {
        try { $excel.Quit() } catch { }
        try { [System.Runtime.InteropServices.Marshal]::ReleaseComObject($excel) | Out-Null } catch { }
        try { [GC]::Collect() } catch { }
    }
}

$outObj = [ordered]@{
    oracle = [ordered]@{
        source = 'desktop-vm'
        excelVersion = $ver
        excelBuild = $build
        culture = $culture
        generated = $generated
    }
    fixtures = @($resultFixtures)
}
if ($null -ne $fatal) {
    $outObj['error'] = $fatal
}
try {
    $json = $outObj | ConvertTo-Json -Depth 8
    [System.IO.File]::WriteAllText($resultsPath, $json, [System.Text.UTF8Encoding]::new($false))
    Write-Log "wrote results ($($json.Length) chars)"
} catch {
    Write-Log "write results failed: $($_.Exception.Message)"
    throw
}
