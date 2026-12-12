#!/bin/sh
# Differential conformance run: execute every probe under both node and
# samengine and report where they disagree.
#
# The engine's stated goal is to match V8. Hand-written expectations encode
# whatever the author believed at the time -- and have already been wrong
# here, with three cases whose expected values were simply miscalculated.
# Running the real V8 as an oracle avoids that entirely: any disagreement is
# either an engine bug or a deliberate deviation, and both deserve a decision.
#
# Usage:
#   tests/conformance/run.sh [path-to-samengine-binary]
#
# Exit status is 0 when every probe agrees, 1 otherwise.
#
# Environment:
#   NODE   node executable (default: node)
#   BIN    samengine executable (default: bin/samengine, then ../samengine_bin)
#   TIMEOUT per-probe seconds (default: 10) -- a hang is a failure, and the
#           super-chain bug used to spin forever, so a hard limit is required.

set -u

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)

NODE=${NODE:-node}
TIMEOUT=${TIMEOUT:-10}

if [ $# -ge 1 ]; then
	BIN=$1
elif [ -n "${BIN:-}" ]; then
	:
elif [ -x "$root/bin/samengine" ]; then
	BIN=$root/bin/samengine
elif [ -x "$root/samengine_bin" ]; then
	BIN=$root/samengine_bin
else
	echo "error: no samengine binary; pass one as \$1 or set BIN" >&2
	exit 2
fi

if ! command -v "$NODE" >/dev/null 2>&1; then
	echo "error: '$NODE' not found; the oracle is mandatory (set NODE=)" >&2
	exit 2
fi

tmp=${TMPDIR:-/tmp}/seconf.$$
mkdir -p "$tmp"
trap 'rm -rf "$tmp"' EXIT INT TERM

pass=0
fail=0
failed_names=""

# compare <label> <file>
compare() {
	label=$1
	file=$2

	timeout "$TIMEOUT" "$NODE" "$file" >"$tmp/n.out" 2>&1
	n_rc=$?
	timeout "$TIMEOUT" "$BIN" -f "$file" >"$tmp/s.out" 2>&1
	s_rc=$?

	# 124 means the probe was killed for exceeding TIMEOUT: an engine hang is
	# always a failure, never a match, even if both sides time out.
	if [ "$s_rc" -eq 124 ]; then
		fail=$((fail + 1))
		failed_names="$failed_names
  $label: HANG (>${TIMEOUT}s)"
		return
	fi
	if [ "$n_rc" -eq 124 ]; then
		# Oracle hung: the probe is unusable, not an engine failure.
		return
	fi

	if [ "$n_rc" -eq "$s_rc" ] && cmp -s "$tmp/n.out" "$tmp/s.out"; then
		pass=$((pass + 1))
		return
	fi

	fail=$((fail + 1))
	failed_names="$failed_names
  $label: rc node=$n_rc sam=$s_rc"
	echo "--- FAIL $label"
	diff "$tmp/n.out" "$tmp/s.out" | head -20
}

echo "oracle: $("$NODE" -v 2>/dev/null || echo "$NODE")"
echo "engine: $BIN"
echo

# Whole-suite probes: one file covering many related cases, so a single run
# exercises the area end to end.
for f in "$here"/*.js; do
	[ -f "$f" ] || continue
	compare "suite/$(basename "$f")" "$f"
done

# Single-case probes: each isolates one construct, which is what makes a
# disagreement point at a specific rule instead of a whole subsystem.
for f in "$here"/probes/*.js; do
	[ -f "$f" ] || continue
	compare "probe/$(basename "$f")" "$f"
done

echo
echo "resolved: $pass   failed: $fail"
if [ "$fail" -ne 0 ]; then
	printf '%s\n' "$failed_names"
	exit 1
fi
echo "all probes agree with $NODE"
