#!/bin/sh
# cat that stalls for CAT_STALL seconds after it reads a lock's since file,
# so the shell running it acts on what it read a moment before.
out=$("$REAL_CAT" "$@") || exit $?
case "$1" in *since) sleep "${CAT_STALL:-1}" ;; esac
printf '%s\n' "$out"
