# cat that stalls after it reads a lock's since file, so the shell acts on
# what it read before: with CAT_GATE, it marks the read there and stalls
# until $CAT_GATE/open exists, else it stalls a second.
cat() {
	slowcat_out=$(command cat "$@") || return $?
	case "$1" in
	*since)
		if [ -n "$CAT_GATE" ]; then
			: > "$CAT_GATE/read.$$"
			until [ -e "$CAT_GATE/open" ]; do sleep 0.05; done
		else
			sleep 1
		fi ;;
	esac
	printf '%s\n' "$slowcat_out"
}
