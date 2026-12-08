# cat that stalls after it reads a lock's since file, so the shell running it
# acts on what it read before: with CAT_GATE, it marks the read there and
# stalls until $CAT_GATE/open exists, else it stalls a second.
out=$("$REAL_CAT" "$@") || exit $?
case "$1" in
*since)
	if [ -n "$CAT_GATE" ]; then
		: > "$CAT_GATE/read.$$"
		until [ -e "$CAT_GATE/open" ]; do sleep 0.05; done
	else
		sleep 1
	fi ;;
esac
printf '%s\n' "$out"
