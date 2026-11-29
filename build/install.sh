#!/usr/bin/env bash
# Rebuilds the ViDe2D programs from this checkout and installs them for the
# current user. Run it after every change to the runtime: the studio starts
# `vide-run` from PATH (or from next to the studio), so an old copy there
# runs old code.
#
#   build/install.sh            # vide-run only (the runtime)
#   build/install.sh all        # vide-run, vide-studio and vide-client
#   PREFIX=/some/bin build/install.sh   # install elsewhere (default ~/.local/bin)
set -euo pipefail

cd "$(dirname "$0")/.."
prefix="${PREFIX:-$HOME/.local/bin}"
what="${1:-runtime}"

case "$what" in
runtime) cmds=(vide-run) ;;
all) cmds=(vide-run vide-studio vide-client) ;;
*)
	echo "usage: $0 [runtime|all]" >&2
	exit 2
	;;
esac

mkdir -p "$prefix"
for c in "${cmds[@]}"; do
	tmp="$prefix/.$c.new.$$"
	go build -trimpath -o "$tmp" "./cmd/$c"
	mv -f "$tmp" "$prefix/$c" # atomic: a running copy keeps its old file
	echo "installed $prefix/$c"
done

case ":$PATH:" in
*":$prefix:"*) ;;
*) echo "note: $prefix is not in PATH" >&2 ;;
esac
