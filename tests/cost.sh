#!/usr/bin/env bash
# Linux process samples for report.mjs. Redirect stdout to the external run directory.
set -eu
export LC_ALL=C
server=${1:?expected server PID}
bots=${2:?expected bots PID}
[[ $server =~ ^[0-9]+$ && $bots =~ ^[0-9]+$ ]] || exit 2
ticks=$(getconf CLK_TCK)
page=$(getconf PAGESIZE)
while [[ -r /proc/$server/stat && -r /proc/$bots/stat ]]; do
  # The two binary names are single words. Fields 14 and 15 are CPU ticks,
  # and field 24 is the resident set in pages.
  awk -v now="$(date +%s%3N)" -v ticks="$ticks" -v page="$page" '
    $3 == "Z" || ($2 != "(server)" && $2 != "(bots)") { exit 1 }
    {
      printf "{\"Time\":%s,\"Process\":\"%s\",\"CPU\":%.6f,\"RSS\":%.0f}\n",
        now, substr($2, 2, length($2)-2), ($14+$15)/ticks, $24*page
    }
  ' "/proc/$server/stat" "/proc/$bots/stat" || break
  sleep 2
done
