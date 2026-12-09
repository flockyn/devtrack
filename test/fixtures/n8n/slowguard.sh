# mkdir and rmdir that, as $GUARD_STEP, stall right after they make or
# remove a takeover guard, so a signal lands then: they mark it as
# $GUARD_GATE/$GUARD_STEP and stall until $GUARD_GATE/open exists.
slowguard() {
	case "$1 $2" in
	"$GUARD_STEP "*.takeover)
		: > "$GUARD_GATE/$1"
		until [ -e "$GUARD_GATE/open" ]; do sleep 0.05; done ;;
	esac
}
mkdir() { command mkdir "$@" || return $?; slowguard mkdir "$1"; }
rmdir() { command rmdir "$@" || return $?; slowguard rmdir "$1"; }
