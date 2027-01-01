#!/usr/bin/env bash
set -euo pipefail
umask 077

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SUS_HOME="${SUS_HOME:-$HOME/sus}"
PREFIX="${PREFIX:-}"
[[ -n "$PREFIX" ]] || { echo "PREFIX is not set; run this from Termux." >&2; exit 1; }

sources=(
  "$ROOT/scripts/termux-start.sh"
  "$ROOT/scripts/termux-stop.sh"
  "$ROOT/scripts/termux-status.sh"
  "$ROOT/scripts/termux-update.sh"
  "$ROOT/scripts/susctl.sh"
  "$ROOT/internal/versioning/manifest.json"
)
for source in "${sources[@]}"; do
  [[ -f "$source" && -r "$source" ]] || { echo "Required source file is missing or unreadable: $source" >&2; exit 1; }
done
[[ -s "${sources[5]}" ]] || { echo "Version manifest is empty; refusing installation." >&2; exit 1; }

scripts_dir="$SUS_HOME/scripts"
manager_dir="$PREFIX/bin"
mkdir -p "$scripts_dir" "$manager_dir" "$SUS_HOME/backups"
chmod 700 "$SUS_HOME" "$scripts_dir"
stage="$(mktemp -d "$SUS_HOME/.termux-install.XXXXXX")"
backup="$(mktemp -d "$SUS_HOME/backups/termux-helpers.XXXXXX")"
mkdir -p "$stage/scripts" "$stage/bin"
committed=0
backups_ready=0

cleanup() {
  if (( ! committed && backups_ready )); then
    for name in termux-start.sh termux-stop.sh termux-status.sh termux-update.sh; do
      if [[ -e "$backup/$name" ]]; then mv -f "$backup/$name" "$scripts_dir/$name"; else rm -f "$scripts_dir/$name"; fi
    done
    if [[ -e "$backup/susctl" ]]; then mv -f "$backup/susctl" "$manager_dir/susctl"; else rm -f "$manager_dir/susctl"; fi
    if [[ -e "$backup/manifest.json" ]]; then mv -f "$backup/manifest.json" "$SUS_HOME/manifest.json"; else rm -f "$SUS_HOME/manifest.json"; fi
  fi
  rm -rf "$stage"
  if (( ! committed )); then rmdir "$backup" 2>/dev/null || true; fi
}
trap cleanup EXIT

cp "${sources[0]}" "$stage/scripts/termux-start.sh"
cp "${sources[1]}" "$stage/scripts/termux-stop.sh"
cp "${sources[2]}" "$stage/scripts/termux-status.sh"
cp "${sources[3]}" "$stage/scripts/termux-update.sh"
cp "${sources[4]}" "$stage/bin/susctl"
cp "${sources[5]}" "$stage/manifest.json"
chmod 700 "$stage/scripts/"*.sh "$stage/bin/susctl"
chmod 600 "$stage/manifest.json"
for script in "$stage/scripts/"*.sh "$stage/bin/susctl"; do
  bash -n "$script"
done

for name in termux-start.sh termux-stop.sh termux-status.sh termux-update.sh; do
  [[ ! -e "$scripts_dir/$name" ]] || cp -p "$scripts_dir/$name" "$backup/$name"
done
[[ ! -e "$manager_dir/susctl" ]] || cp -p "$manager_dir/susctl" "$backup/susctl"
[[ ! -e "$SUS_HOME/manifest.json" ]] || cp -p "$SUS_HOME/manifest.json" "$backup/manifest.json"
backups_ready=1

mv -f "$stage/scripts/termux-start.sh" "$scripts_dir/termux-start.sh"
mv -f "$stage/scripts/termux-stop.sh" "$scripts_dir/termux-stop.sh"
mv -f "$stage/scripts/termux-status.sh" "$scripts_dir/termux-status.sh"
mv -f "$stage/scripts/termux-update.sh" "$scripts_dir/termux-update.sh"
mv -f "$stage/bin/susctl" "$manager_dir/susctl"
mv -f "$stage/manifest.json" "$SUS_HOME/manifest.json"
chmod 700 "$scripts_dir"/*.sh "$manager_dir/susctl"
chmod 600 "$SUS_HOME/manifest.json"

committed=1
echo "Termux helpers and version manifest installed."
echo "Existing helper/manifest backups (if any): $backup"
echo "The running SUS process and binary were not stopped or replaced."
echo "Check the installation with: susctl status"
