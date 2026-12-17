# Optional Windows diagnostics. Write JSONL to stdout.
param([Parameter(Mandatory)][int]$ProcessId)
$p = Get-Process -Id $ProcessId -ErrorAction Stop
if ($p.ProcessName -notin 'server','bots') { throw 'Expected the local server or bots PID' }
while (!$p.HasExited) {
    $p.Refresh()
    [PSCustomObject]@{
        Time=[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
        Process=$p.ProcessName
        CPU=$p.TotalProcessorTime.TotalSeconds
        RSS=$p.WorkingSet64
    } | ConvertTo-Json -Compress
    Start-Sleep -Seconds 2
}
