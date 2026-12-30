#!/bin/sh
# Tests plugin.sh with a stand-in for the automatio command.
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
work="$(mktemp -d)"
cd "$work"
mkdir bin
cat > bin/automatio <<'STAND_IN'
#!/bin/sh
printf '%s\n' "$@" > args
printf '%s' "$AUTOMATIO_API_KEY" > key
cat > goal
while [ $# -gt 0 ]; do
  [ "$1" = --output ] && echo answer > "$2"
  shift
done
exit "${STAND_IN_EXIT:-0}"
STAND_IN
chmod +x bin/automatio
PATH="$work/bin:$PATH"
export PATH

is() {
  [ "$2" = "$3" ] || {
    echo "FAIL $1: got '$2', want '$3'" >&2
    exit 1
  }
  echo "ok   $1"
}
code() {
  if "$@" >out 2>err; then echo 0; else echo $?; fi
}

is "no key" "$(code env PLUGIN_GOAL=x sh "$here/plugin.sh")" 2
is "no goal" "$(code env PLUGIN_API_KEY=k sh "$here/plugin.sh")" 2
is "bad time" "$(code env PLUGIN_API_KEY=k PLUGIN_GOAL=x PLUGIN_WAIT_MINUTES=1h sh "$here/plugin.sh")" 2

# shellcheck disable=SC2016 # the point is that nothing here is run
goal='--help $(touch owned) `touch owned`; "x"'
is "a task" "$(code env PLUGIN_API_KEY=k PLUGIN_GOAL="$goal" PLUGIN_OUTPUT=a/b.md PLUGIN_WAIT_MINUTES=5 PLUGIN_CONTINUE=t0 sh "$here/plugin.sh")" 0
is "the goal is text" "$(cat goal)" "$goal"
is "nothing in it ran" "$(test -e owned && echo yes || echo no)" no
is "the arguments" "$(tr '\n' ' ' < args)" "run --file - --output a/b.md --id-file a/b.md.task-id --timeout 5m --continue=t0 "
is "the key" "$(cat key)" k
is "the answer is printed" "$(cat out)" answer
is "the exit code comes through" "$(code env STAND_IN_EXIT=4 PLUGIN_API_KEY=k PLUGIN_GOAL=x sh "$here/plugin.sh")" 4
is "a failed task prints nothing" "$(cat out)" ""
