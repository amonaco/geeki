#!/usr/bin/env bash
# Runs Geeki's development servers in the background.
set -euo pipefail
cd "$(dirname "$0")"
ROOT=$PWD
RUN_DIR=$ROOT/.run

# Your own settings and secrets, kept out of version control. See .env.example.
if [ -f .env ]; then
  set -a
  . ./.env
  set +a
fi

export GEEKI_ADDR=${GEEKI_ADDR:-127.0.0.1:8080}
export GEEKI_DB=${GEEKI_DB:-$ROOT/data/geeki.db}
export GEEKI_API=${GEEKI_API:-http://$GEEKI_ADDR}
WEB_PORT=${GEEKI_WEB_PORT:-5173}
export GEEKI_URL=${GEEKI_URL:-http://localhost:$WEB_PORT}

API_BIN=$RUN_DIR/geeki-api
VITE=$ROOT/frontend/node_modules/vite/bin/vite.js

usage() {
  cat <<USAGE
Usage: ./manage.sh <api|web|all> <start|stop|restart|status|logs>

  api   Go API        http://$GEEKI_ADDR
  web   Vue front end http://localhost:$WEB_PORT  (open this one)
  all   both

Logs and process ids are kept in .run/, the database in data/.
USAGE
}

die() { echo "error: $*" >&2; exit 1; }
need() { command -v "$1" >/dev/null || die "$1 is not installed"; }

url() { if [ "$1" = api ]; then echo "http://$GEEKI_ADDR"; else echo "http://localhost:$WEB_PORT"; fi; }
probe() { if [ "$1" = api ]; then echo "$(url api)/api/config"; else url web; fi; }
marker() { if [ "$1" = api ]; then echo "$API_BIN"; else echo "$VITE"; fi; }

# Prints the pid if the service is running. The command line is checked too, so
# a stale pid file never points at someone else's process.
pid_of() {
  local pid
  pid=$(cat "$RUN_DIR/$1.pid" 2>/dev/null) || return 1
  [ -n "$pid" ] || return 1
  case "$(ps -ww -p "$pid" -o command= 2>/dev/null)" in
    *"$(marker "$1")"*) echo "$pid" ;;
    *) return 1 ;;
  esac
}

start() {
  local svc=$1 pid
  if pid=$(pid_of "$svc"); then
    echo "$svc is already running (pid $pid): $(url "$svc")"
    return
  fi
  if curl -s -o /dev/null --max-time 2 "$(url "$svc")"; then
    die "something else is already using $(url "$svc")"
  fi
  mkdir -p "$RUN_DIR"

  if [ "$svc" = api ]; then
    need go
    echo "building api..."
    (cd backend && go build -o "$API_BIN" ./cmd/geeki)
    nohup "$API_BIN" >"$RUN_DIR/api.log" 2>&1 </dev/null &
  else
    need node
    if [ ! -f "$VITE" ]; then
      need npm
      echo "installing front-end packages..."
      (cd frontend && npm install)
    fi
    (cd frontend && exec nohup node "$VITE" --port "$WEB_PORT" --strictPort) >"$RUN_DIR/web.log" 2>&1 </dev/null &
  fi
  pid=$!
  echo "$pid" >"$RUN_DIR/$svc.pid"

  local i
  for i in $(seq 1 50); do
    if ! kill -0 "$pid" 2>/dev/null; then break; fi
    if curl -s -o /dev/null --max-time 2 "$(probe "$svc")"; then
      echo "$svc started (pid $pid): $(url "$svc")"
      return
    fi
    sleep 0.2
  done
  tail -n 20 "$RUN_DIR/$svc.log" >&2
  stop "$svc" >/dev/null
  die "$svc did not start, see .run/$svc.log"
}

stop() {
  local svc=$1 pid i
  if ! pid=$(pid_of "$svc"); then
    rm -f "$RUN_DIR/$svc.pid"
    echo "$svc is not running"
    return
  fi
  kill "$pid"
  for i in $(seq 1 60); do # the API allows open requests 10s to finish
    if ! kill -0 "$pid" 2>/dev/null; then
      rm -f "$RUN_DIR/$svc.pid"
      echo "$svc stopped"
      return
    fi
    sleep 0.2
  done
  die "$svc (pid $pid) did not stop"
}

status() {
  local pid
  if pid=$(pid_of "$1"); then echo "$1 running (pid $pid): $(url "$1")"; else echo "$1 stopped"; fi
}

case "${1:-}" in
  api | web) services=$1 ;;
  all) services="api web" ;;
  *) usage; exit 1 ;;
esac

case "${2:-}" in
  start | stop | status) for s in $services; do "$2" "$s"; done ;;
  restart) for s in $services; do stop "$s"; start "$s"; done ;;
  logs)
    files=()
    for s in $services; do
      if [ -f "$RUN_DIR/$s.log" ]; then files+=("$RUN_DIR/$s.log"); fi
    done
    [ ${#files[@]} -gt 0 ] || die "no logs yet"
    exec tail -n 50 -f "${files[@]}"
    ;;
  *) usage; exit 1 ;;
esac
