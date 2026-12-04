#!/bin/sh
# Written by "devtrack install"; "devtrack uninstall" removes it.
# Runs the hook Git would run without DevTrack and keeps its exit code.
hook=post-commit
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
if [ -x "$dir/$hook" ]; then
	"$dir/$hook" "$@"
	status=$?
fi
"$devtrack" hook "$hook" "$@" </dev/null >/dev/null 2>&1
exit "$status"
