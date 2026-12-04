#!/bin/sh
# Written by "devtrack install"; "devtrack uninstall" removes it.
# Runs the hook Git would run without DevTrack and keeps its exit code.
hook=pre-commit
previous=''
if [ -n "$previous" ]; then
	dir=$previous
elif [ -z "$GIT_DIR" ] && [ -d .git ]; then
	dir=.git/hooks
else
	dir=$(git rev-parse --git-common-dir 2>/dev/null)/hooks
fi
if [ -x "$dir/$hook" ]; then
	exec "$dir/$hook" "$@"
fi
exit 0
