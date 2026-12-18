<#
.SYNOPSIS
Compare Jordanfish in the working tree with a Git revision using the current benchmarks.
.EXAMPLE
.\benchmark.ps1 HEAD~1 -Samples 7
.EXAMPLE
.\benchmark.ps1 -Bench . -Benchtime 500ms
#>
param(
    [Parameter(Position = 0)]
    [string]$Baseline,
    [ValidateRange(1, 1000)]
    [int]$Samples = 5,
    [string]$Bench = '^BenchmarkSearch$',
    [string]$Benchtime = '3x'
)

$ErrorActionPreference = 'Stop'

function Get-BenchmarkMedian([double[]]$Values) {
    $sorted = @($Values | Sort-Object)
    $middle = [math]::Floor($sorted.Count / 2)
    if ($sorted.Count % 2) { return $sorted[$middle] }
    return ($sorted[$middle - 1] + $sorted[$middle]) / 2
}

function Invoke-BenchmarkSample($Binary, $Results) {
    $lines = & $Binary '-test.run=^$' "-test.bench=$Bench" "-test.benchtime=$Benchtime" '-test.benchmem'
    if ($LASTEXITCODE -ne 0) { throw "Benchmark failed in $Binary`n$($lines -join [Environment]::NewLine)" }
    foreach ($line in $lines) {
        # Go prints the name and iteration count, then value/unit pairs.
        if ($line -notmatch '^(Benchmark\S+?)(?:-\d+)?\s+\d+\s+') { continue }
        $name = $Matches[1] -replace '^Benchmark', ''
        $fields = $line.Trim() -split '\s+'
        for ($i = 2; $i -lt $fields.Length; $i += 2) {
            $key = "$name $($fields[$i + 1])"
            $Results[$key] += @([double]$fields[$i])
        }
    }
    if (!$Results.Count) { throw "No benchmarks matched '$Bench'." }
}

$work = $null
Push-Location -LiteralPath $PSScriptRoot
try {
    $engineFiles = @(':(top,glob)*.go', ':(top,glob)go.*', ':!*_test.go')
    if (!$Baseline) {
        $changes = git status --porcelain --untracked-files=all -- @engineFiles
        if ($LASTEXITCODE -ne 0) { throw 'Cannot read Git status.' }
        if ($changes) {
            $Baseline = 'HEAD'
        } else {
            # Skip test-only and documentation commits.
            $Baseline = git log -1 --skip=1 --format=%H -- @engineFiles
            if (!$Baseline) { throw 'No previous engine commit found. Specify a baseline revision.' }
        }
    }
    $commit = git rev-parse --verify --quiet --end-of-options "${Baseline}^{commit}"
    if ($LASTEXITCODE -ne 0) { throw "Unknown baseline revision '$Baseline'." }
    Write-Host "Baseline $(git log -1 --format='%h %s' $commit) vs working tree"

    $tempRoot = (Get-Item -LiteralPath ([IO.Path]::GetTempPath())).FullName
    $work = New-Item -ItemType Directory -Path (Join-Path $tempRoot "Jordanfish-bench-$([guid]::NewGuid())")
    $dir = $work.FullName
    git archive -o "$dir/base.zip" $commit -- @engineFiles
    if ($LASTEXITCODE -ne 0) { throw "Cannot export $commit." }
    Expand-Archive -LiteralPath "$dir/base.zip" -DestinationPath "$dir/base"
    $current = New-Item -ItemType Directory -Path "$dir/current"
    Get-ChildItem -File -Path '*.go', 'go.*' -Exclude '*_test.go' |
        Copy-Item -Destination $current.FullName

    # Compile once per version with the same benchmarks, even for older commits.
    $results = @{ base = [ordered]@{}; current = [ordered]@{} }
    foreach ($version in 'base', 'current') {
        Copy-Item -LiteralPath benchmark_test.go -Destination "$dir/$version"
        go test -C "$dir/$version" -c -o "$dir/$version.test.exe" .
        if ($LASTEXITCODE -ne 0) { throw "Cannot build $version with the current benchmark suite." }
    }

    for ($i = 1; $i -le $Samples; $i++) {
        Write-Host "Sample $i/$Samples"
        # Alternate which engine runs first to reduce timing bias.
        $order = if ($i % 2) { 'base', 'current' } else { 'current', 'base' }
        foreach ($version in $order) {
            Invoke-BenchmarkSample "$dir/$version.test.exe" $results[$version]
        }
    }

    if ($results.base.Count -ne $results.current.Count) { throw 'Benchmark metrics differ between versions.' }
    $rows = foreach ($key in $results.base.Keys) {
        if ($results.base[$key].Count -ne $Samples -or $results.current[$key].Count -ne $Samples) {
            throw "Missing or duplicate samples for $key."
        }
        $old = Get-BenchmarkMedian $results.base[$key]
        $new = Get-BenchmarkMedian $results.current[$key]
        $name, $unit = $key -split ' '
        if ($unit -eq 'ns/op' -and $old -ge 1e6) {
            $unit = 'ms/op'
            $old /= 1e6
            $new /= 1e6
        }
        $change = if ($old -eq $new) { '0%' } elseif ($old -eq 0) { 'n/a' } else {
            '{0:+0.0%;-0.0%;0%}' -f ($new / $old - 1)
        }
        [pscustomobject]@{
            Benchmark = $name
            Metric = $unit
            Baseline = [math]::Round($old, 2)
            Current = [math]::Round($new, 2)
            Change = $change
        }
    }
    Write-Host 'Medians. Lower time is faster. Higher nodes/s is faster.'
    $rows | Format-Table -AutoSize
} finally {
    Pop-Location
    if ($work -and (Resolve-Path -LiteralPath $dir).Path -eq (Join-Path $tempRoot $work.Name)) {
        Remove-Item -LiteralPath $dir -Recurse -Force
    }
}
