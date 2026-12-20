#!/bin/sh
# Example Ciel plugin: receives one JSON line on stdin and shows a desktop
# notification when notify-send is available. Copy this directory to
# ~/.config/ciel/plugins/notify/ to enable it.

payload=$(cat)
event=$(printf '%s' "$payload" | sed -n 's/.*"event":"\([^"]*\)".*/\1/p')
title=$(printf '%s' "$payload" | sed -n 's/.*"title":"\([^"]*\)".*/\1/p')

[ -n "$event" ] || event="event"
[ -n "$title" ] || title="now playing"

if command -v notify-send >/dev/null 2>&1; then
  notify-send "Ciel · $event" "$title"
fi
