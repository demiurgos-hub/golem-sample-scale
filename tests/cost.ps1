# Optional Windows diagnostics. Write JSONL to stdout.
$proc=Get-Process -Name bots,server | Where-Object Path -like "$PWD\bin\*"
while (($proc | Where-Object { !$_.HasExited }).Count -eq 2) {
    foreach ($p in $proc) {
        $p.Refresh()
        [PSCustomObject]@{
            Time=[DateTimeOffset]::UtcNow.ToUnixTimeMilliseconds()
            Process=$p.ProcessName
            CPU=$p.TotalProcessorTime.TotalSeconds
            RSS=$p.WorkingSet64
        } | ConvertTo-Json -Compress
    }
    Start-Sleep -Seconds 2
}
