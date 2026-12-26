#!/usr/bin/env bash
#
# Breaks a highly available Gexec on purpose and checks that jobs, dispatch
# and schedules survive it. Needs docker, go, curl and jq.
#
#   hack/ha/test.sh              run everything
#   KEEP=1 hack/ha/test.sh       leave the stack running afterwards
#   SKIP_SCHEDULE=1 ...          skip the slow check of schedules
#
set -uo pipefail

DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$DIR/../.." && pwd)"

LB="http://localhost:${HA_PORT:-18080}"
S1="http://localhost:${HA_PORT_1:-18081}"
S2="http://localhost:${HA_PORT_2:-18082}"
M1="http://localhost:${HA_METRICS_1:-18091}"
M2="http://localhost:${HA_METRICS_2:-18092}"

PASSED=0
FAILED=0
TOKEN=""
TEMPLATE=""

compose() { docker compose -p gexec-ha -f "$DIR/compose.yml" "$@"; }
psql() { compose exec -T postgres psql -U gexec -d gexec -At -c "$1"; }
step() { printf '\n\033[1m== %s\033[0m\n' "$*"; }
note() { printf '   %s\n' "$*"; }

pass() { PASSED=$((PASSED + 1)); printf '   \033[32mPASS\033[0m %s\n' "$*"; }
fail() { FAILED=$((FAILED + 1)); printf '   \033[31mFAIL\033[0m %s\n' "$*"; }

check() {
  local description="$1"
  shift

  if "$@"; then pass "$description"; else fail "$description"; fi
}

cleanup() {
  if [ "${KEEP:-}" = "1" ]; then
    note "leaving the stack running, remove it with: docker compose -p gexec-ha -f hack/ha/compose.yml down -v"
  else
    compose down -v --remove-orphans >/dev/null 2>&1
  fi

  rm -f "$DIR/state/hold"
}

trap cleanup EXIT

build() {
  step "Building the binaries"

  local arch
  arch="$(docker info --format '{{.Architecture}}')"

  case "$arch" in
    aarch64 | arm64) arch=arm64 ;;
    x86_64 | amd64) arch=amd64 ;;
  esac

  mkdir -p "$ROOT/bin/linux"

  (
    cd "$ROOT" || exit 1

    for binary in gexec-server gexec-runner; do
      GOOS=linux GOARCH="$arch" CGO_ENABLED=0 go build -tags netgo -o "bin/linux/$binary" "./cmd/$binary" || exit 1
    done
  ) || { echo "build failed"; exit 1; }
}

# wait_for <timeout seconds> <description> <command...>
wait_for() {
  local timeout="$1" description="$2"
  shift 2

  local deadline=$((SECONDS + timeout))

  while [ "$SECONDS" -lt "$deadline" ]; do
    if "$@" >/dev/null 2>&1; then return 0; fi

    sleep 1
  done

  note "timed out after ${timeout}s waiting for: $description"

  return 1
}

api() {
  local base="$1" method="$2" path="$3"
  shift 3

  curl -sS -X "$method" -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' "$base/api/v1$path" "$@"
}

ready() { [ "$(curl -s -o /dev/null -w '%{http_code}' "$1/readyz")" = "200" ]; }
not_ready() { [ "$(curl -s -o /dev/null -w '%{http_code}' "$1/readyz")" = "503" ]; }

login() {
  TOKEN="$(curl -sS -X POST -H 'Content-Type: application/json' -d '{"username":"admin","password":"admin"}' "$LB/api/v1/auth/login" | jq -r '.token // empty')"

  [ -n "$TOKEN" ]
}

new_execution() {
  api "${1:-$LB}" POST /projects/demo/executions -d "{\"template_id\":\"$TEMPLATE\"}" | jq -r '.id // empty'
}

status_of() { api "$LB" GET "/projects/demo/executions/$1" | jq -r '.status // empty'; }
has_status() { [ "$(status_of "$1")" = "$2" ]; }

output_of() { api "$LB" GET "/projects/demo/executions/$1/output" | jq -r '.[]?.content // empty' 2>/dev/null; }

# holder prints the server the runner is connected to.
holder() {
  local m connected disconnected

  for n in 1 2; do
    m="M$n"
    m="${!m}"

    connected="$(curl -s "$m/metrics" | awk '/^gexec_server_runner_connections_total\{result="connected"\}/ {print $2}')"
    disconnected="$(curl -s "$m/metrics" | awk '/^gexec_server_runner_connections_total\{result="disconnected"\}/ {print $2}')"

    if [ "$(echo "${connected:-0} - ${disconnected:-0}" | bc)" -gt 0 ] 2>/dev/null; then
      echo "$n"

      return 0
    fi
  done

  return 1
}

# The demo has a runner for each of its projects, this is the one of "demo".
runner_status() { psql "SELECT r.status FROM runners r JOIN projects p ON p.id = r.project_id WHERE p.slug = 'demo'"; }
runner_is() { [ "$(runner_status)" = "$1" ]; }
executions_at_least() { [ "$(psql "SELECT count(*) FROM executions")" -ge "$1" ]; }

start_stack() {
  step "Starting the stack"

  compose up -d --wait server-1 server-2 || { compose logs --tail 40 server-1 server-2; exit 1; }
  compose up -d lb

  wait_for 60 "login through the load balancer" login || exit 1

  TEMPLATE="$(api "$LB" GET /projects/demo/templates/ping-site | jq -r '.id // empty')"
  [ -n "$TEMPLATE" ] || { echo "demo template not found"; exit 1; }

  # The demo repository lives on GitHub, the runner has a local one. And the
  # executions of the demo history must not be handed to the runner.
  psql "UPDATE repositories SET url = 'file:///srv/repo.git'" >/dev/null
  psql "UPDATE executions SET status = 'success'" >/dev/null

  compose up -d runner

  wait_for 60 "the runner to be idle" runner_is idle || exit 1

  note "the runner is connected to server-$(holder)"
}

scenario_basic() {
  step "Jobs run, whichever server takes the request"

  local first second

  first="$(new_execution "$S1")"
  second="$(new_execution "$S2")"

  check "an execution created on server-1 succeeds" wait_for 60 "execution $first" has_status "$first" success
  check "an execution created on server-2 succeeds" wait_for 60 "execution $second" has_status "$second" success
  check "the output has the colors of the tool in it" bash -c "$(declare -f output_of api); TOKEN='$TOKEN'; LB='$LB'; output_of '$first' | grep -q $'\\033\\[32m'"
}

scenario_crash() {
  step "A server crashes in the middle of a job"

  touch "$DIR/state/hold"

  local id server other
  id="$(new_execution "$LB")"

  wait_for 30 "the job to run" has_status "$id" running || fail "the job did not start"
  wait_for 30 "some output" bash -c "$(declare -f output_of api); TOKEN='$TOKEN'; LB='$LB'; output_of '$id' | grep -q 'tick 2'"

  server="$(holder)" || { fail "no server holds the runner"; return; }
  other=$((3 - server))

  note "killing server-$server, which holds the runner"
  compose kill -s KILL "server-$server" >/dev/null

  check "the runner finds the other server and the job goes on" wait_for 60 "runner busy again" runner_is busy
  check "the job is not failed by the crash" has_status "$id" running

  rm -f "$DIR/state/hold"

  check "the job finishes" wait_for 60 "execution $id" has_status "$id" success

  local ticks
  ticks="$(output_of "$id" | grep -c '^tick 1$')"

  check "no output was stored twice" test "$ticks" = 1
  check "the runner is idle afterwards" wait_for 60 "the runner to be idle" runner_is idle

  local next
  next="$(new_execution "$LB")"

  check "new jobs run on the remaining server-$other" wait_for 60 "execution $next" has_status "$next" success

  step "The crashed server comes back"

  compose start "server-$server" >/dev/null

  local m="M$server"

  check "it becomes ready again" wait_for 60 "server-$server to be ready" ready "${!m}"
}

scenario_nats_node() {
  step "One node of the NATS cluster goes away"

  compose stop nats-1 >/dev/null

  sleep 3

  local id
  id="$(new_execution "$LB")"

  check "jobs still run" wait_for 60 "execution $id" has_status "$id" success
  check "both servers stay ready" bash -c "$(declare -f ready); ready '$M1' && ready '$M2'"

  compose start nats-1 >/dev/null
}

scenario_nats_outage() {
  step "The whole NATS cluster goes away"

  compose stop nats-1 nats-2 nats-3 >/dev/null

  check "the servers report not ready" wait_for 30 "not ready" bash -c "$(declare -f not_ready); not_ready '$M1' && not_ready '$M2'"
  check "the liveness stays ok, nothing gets restarted" bash -c "curl -sf '$M1/healthz' >/dev/null && curl -sf '$M2/healthz' >/dev/null"

  local id
  id="$(new_execution "$LB")"

  note "execution $id created while there is no queue"

  compose start nats-1 nats-2 nats-3 >/dev/null

  local started=$SECONDS

  check "the servers become ready again" wait_for 60 "ready" bash -c "$(declare -f ready); ready '$M1' && ready '$M2'"

  # A dispatch the queue lost is handed out again by the watchdog, which
  # takes up to a minute and a half.
  check "the execution is not lost" wait_for 180 "execution $id" has_status "$id" success

  note "took $((SECONDS - started))s after the queue was back"

  local next
  next="$(new_execution "$LB")"

  check "new jobs run right away again" wait_for 30 "execution $next" has_status "$next" success
}

scenario_database() {
  step "The database goes away"

  compose stop postgres >/dev/null

  check "the servers report not ready" wait_for 30 "not ready" bash -c "$(declare -f not_ready); not_ready '$M1' && not_ready '$M2'"
  check "the liveness stays ok" bash -c "curl -sf '$M1/healthz' >/dev/null && curl -sf '$M2/healthz' >/dev/null"

  compose start postgres >/dev/null

  check "the servers become ready again" wait_for 90 "ready" bash -c "$(declare -f ready); ready '$M1' && ready '$M2'"

  login

  local id
  id="$(new_execution "$LB")"

  check "jobs run again" wait_for 60 "execution $id" has_status "$id" success
}

scenario_schedule() {
  [ "${SKIP_SCHEDULE:-}" = "1" ] && return

  step "A schedule is triggered once, with two servers"

  local before
  before="$(psql "SELECT count(*) FROM executions")"

  psql "UPDATE schedules SET active = false" >/dev/null

  local schedule
  schedule="$(api "$LB" POST /projects/demo/schedules -d "{\"template_id\":\"$TEMPLATE\",\"name\":\"every minute\",\"cron\":\"* * * * *\",\"active\":true}" | jq -r '.id // empty')"

  check "the schedule is planned" test -n "$(psql "SELECT next_run_at FROM schedules WHERE id = '$schedule'")"

  note "waiting for three runs, about three minutes"

  wait_for 240 "three runs" executions_at_least $((before + 3))

  # Nothing else creates executions at this point, so everything after the
  # schedule was created is its doing.
  local since
  since="$(psql "SELECT created_at FROM schedules WHERE id = '$schedule'")"

  note "executions per minute since the schedule exists:"
  psql "SELECT date_trunc('minute', created_at) || ' -> ' || count(*) FROM executions WHERE created_at >= '$since' GROUP BY date_trunc('minute', created_at) ORDER BY 1" | sed 's/^/     /'

  local duplicates
  duplicates="$(psql "SELECT count(*) FROM (SELECT 1 FROM executions WHERE created_at >= '$since' GROUP BY date_trunc('minute', created_at) HAVING count(*) > 1) t")"

  check "no minute was triggered twice" test "$duplicates" = 0
  check "the last run is recorded" test -n "$(psql "SELECT last_run_at FROM schedules WHERE id = '$schedule'")"

  psql "UPDATE schedules SET active = false" >/dev/null
}

main() {
  build
  start_stack

  scenario_basic
  scenario_crash
  scenario_nats_node
  scenario_nats_outage
  scenario_database
  scenario_schedule

  printf '\n\033[1m%d passed, %d failed\033[0m\n' "$PASSED" "$FAILED"

  [ "$FAILED" = 0 ]
}

main
