REPO="$1"; EXEC="$2"; DAY="$3"
l="$REPO/.git/devtrack.lock"; if [ "$(cat "$l/execution" 2>/dev/null)" = "$EXEC" ]; then rm -rf "$l"; fi
