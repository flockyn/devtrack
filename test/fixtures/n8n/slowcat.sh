# cat that stalls after it reads a lock's since file, so the shell acts on
# what it read before: it marks the read in $CAT_GATE and stalls until
# $CAT_GATE/open exists.
cat() {
	slowcat_out=$(command cat "$@") || return $?
	case "$1" in
	*since)
		: > "$CAT_GATE/read.$$"
		until [ -e "$CAT_GATE/open" ]; do sleep 0.05; done ;;
	esac
	printf '%s\n' "$slowcat_out"
}
