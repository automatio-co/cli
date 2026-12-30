#!/bin/sh
# Runs one Automatio task for Woodpecker, Drone and Harness. They hand the
# settings over as PLUGIN_ variables.
set -eu

fail() {
  echo "automatio: $1" >&2
  exit 2
}

[ -n "${PLUGIN_API_KEY:-}" ] || fail "the setting api_key is empty; set it from a secret"
[ -n "${PLUGIN_GOAL:-}" ] || fail "the setting goal is empty"
output="${PLUGIN_OUTPUT:-automatio-result.md}"
minutes="${PLUGIN_WAIT_MINUTES:-15}"
case "$minutes" in
  '' | *[!0-9]* | 0*) fail "wait_minutes must be a whole number above 0" ;;
esac

export AUTOMATIO_API_KEY="$PLUGIN_API_KEY"
unset PLUGIN_API_KEY
mkdir -p "$(dirname "$output")"
set -- run --file - --output "$output" --id-file "$output.task-id" --timeout "${minutes}m"
if [ -n "${PLUGIN_CONTINUE:-}" ]; then
  set -- "$@" "--continue=$PLUGIN_CONTINUE"
fi
# The goal goes through standard input, so its text is never read as a command or a flag.
status=0
printf '%s' "$PLUGIN_GOAL" | automatio "$@" || status=$?
if [ "$status" = 0 ] && [ "${PLUGIN_PRINT:-true}" != false ]; then
  cat "$output"
fi
exit "$status"
