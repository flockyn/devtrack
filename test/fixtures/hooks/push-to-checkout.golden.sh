#!/bin/sh
# Written by "devtrack install"; "devtrack uninstall" removes it.
# Runs the hook Git would run without DevTrack and keeps its exit code.
hook=push-to-checkout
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
# Without a hook of its own, do what Git does when no push-to-checkout hook exists.
base=HEAD
git rev-parse -q --verify HEAD >/dev/null || base=$(git hash-object -t tree /dev/null)
git update-index -q --ignore-submodules --refresh &&
	git diff-files --quiet --ignore-submodules -- &&
	git diff-index --quiet --cached --ignore-submodules "$base" -- &&
	git read-tree -u -m "$1"
exit
