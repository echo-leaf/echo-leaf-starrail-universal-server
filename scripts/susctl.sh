#!/data/data/com.termux/files/usr/bin/bash
set -euo pipefail

SUS_HOME="${SUS_HOME:-$HOME/sus}"
SCRIPT_DIR="${SUS_SCRIPT_DIR:-$SUS_HOME/scripts}"
START="$SCRIPT_DIR/termux-start.sh"
STOP="$SCRIPT_DIR/termux-stop.sh"
STATUS="$SCRIPT_DIR/termux-status.sh"
UPDATE="$SCRIPT_DIR/termux-update.sh"
LOG_FILE="$SUS_HOME/logs/sus.log"

usage() {
  cat <<'EOF'
SUS Termux manager

Usage:
  susctl start       Start SUS safely
  susctl status      Show service and instance diagnostics
  susctl stop        Stop SUS gracefully
  susctl restart     Stop safely, then start
  susctl logs [N]    Follow the last N log lines (default: 80)
  susctl update FILE SHA256  Verify, back up, and safely replace SUS
  susctl help        Show this help

The manager never force-kills a process. If identity checks fail, inspect
the reported PID and logs instead of deleting the PID file manually.
EOF
}

require_helper() {
  if [[ ! -f "$1" ]]; then
    echo "Required helper is missing: $1" >&2
    echo "Install the Termux helper scripts under: $SCRIPT_DIR" >&2
    exit 1
  fi
}

action="${1:-help}"
case "$action" in
  start)
    require_helper "$START"
    exec bash "$START"
    ;;
  status)
    require_helper "$STATUS"
    exec bash "$STATUS"
    ;;
  stop)
    require_helper "$STOP"
    exec bash "$STOP"
    ;;
  restart)
    require_helper "$STOP"
    require_helper "$START"
    bash "$STOP"
    exec bash "$START"
    ;;
  logs)
    lines="${2:-80}"
    if [[ ! "$lines" =~ ^[1-9][0-9]*$ ]]; then
      echo "Log line count must be a positive integer." >&2
      exit 2
    fi
    if [[ ! -f "$LOG_FILE" ]]; then
      echo "No SUS log file found: $LOG_FILE" >&2
      exit 1
    fi
    exec tail -n "$lines" -f "$LOG_FILE"
    ;;
  update)
    require_helper "$UPDATE"
    shift
    exec bash "$UPDATE" "$@"
    ;;
  help|-h|--help)
    usage
    ;;
  *)
    echo "Unknown command: $action" >&2
    usage >&2
    exit 2
    ;;
esac
