#!/usr/bin/env bash
set -euo pipefail
gamepad=false
check=false
for option in "$@"; do
  case "$option" in
    --gamepad) gamepad=true ;;
    --check) check=true ;;
    *) echo "Usage: bash setup-mineute.sh [--gamepad] [--check]" >&2; exit 2 ;;
  esac
done
if [[ $(uname -s) == Darwin ]]; then
  echo "macOS uses system WebKit. No additional client packages required."
  exit 0
fi
if ! command -v apt-get >/dev/null; then
  echo "Automatic setup supports Debian and Ubuntu. See README for other distributions." >&2
  exit 1
fi
packages=(ffmpeg bubblewrap xdotool libwebkit2gtk-4.1-0 libgl1 libx11-6 libxcursor1 libxrandr2 libxinerama1 libxi6 libxxf86vm1 libpulse0 pulseaudio-utils)
if $gamepad; then packages+=(kmod acl); fi
admin=()
if (( EUID != 0 )); then admin=(sudo); fi
if ! $check; then "${admin[@]}" apt-get update; fi
for lib in libfuse2 libasound2 libgtk-3-0; do
  if apt-cache show "${lib}t64" 2>/dev/null | grep '^Package:' >/dev/null; then lib="${lib}t64"; fi
  packages+=("$lib")
done
missing=()
for pkg in "${packages[@]}"; do
  if [[ $(dpkg-query -W -f='${db:Status-Status}' "$pkg" 2>/dev/null || true) != installed ]]; then
    missing+=("$pkg")
  fi
done
if (( ${#missing[@]} )); then
  echo "Missing packages: ${missing[*]}"
  if $check; then apt-get -s install "${missing[@]}" >/dev/null
  else "${admin[@]}" apt-get install -y "${missing[@]}"; fi
else
  echo 'All required packages installed.'
fi
if $gamepad && [[ ! -w /dev/uinput ]]; then
  echo "Virtual controllers require write access to /dev/uinput."
  if ! $check; then
    if (( EUID == 0 )); then echo "Run as your desktop user without sudo." >&2; exit 1; fi
    if [[ ! -c /dev/uinput ]]; then sudo modprobe uinput; fi
    [[ -c /dev/uinput ]] || { echo 'Kernel uinput device unavailable.' >&2; exit 1; }
    sudo setfacl -m "u:$(id -u):rw" /dev/uinput
    [[ -w /dev/uinput ]] || exit 1
    echo "Granted this user virtual input access for this boot. Repeat --gamepad after reboot."
  fi
fi
echo "Hosting requires an X11 session and working Bubblewrap user namespaces. Restart Mineute after setup."

