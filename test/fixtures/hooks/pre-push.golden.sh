#!/bin/sh
# Written by "devtrack install"; "devtrack uninstall" removes it.
# Runs the hook Git would run without DevTrack and keeps its exit code.
hook=pre-push
previous=''
if [ -n "$previous" ]; then
	dir=$previous
elif [ -z "$GIT_DIR" ] && [ -d .git ]; then
	dir=.git/hooks
else
	dir=$(git rev-parse --git-common-dir 2>/dev/null)/hooks
fi
devtrack='/usr/local/bin/devtrack'
status=0
input=$(cat; echo .)
input=${input%.}
if [ -x "$dir/$hook" ]; then
	printf '%s' "$input" | "$dir/$hook" "$@"
	status=$?
fi
[ "$status" -eq 0 ] || exit "$status"
printf '%s' "$input" | "$devtrack" hook "$hook" "$@" >/dev/null 2>&1
exit "$status"
