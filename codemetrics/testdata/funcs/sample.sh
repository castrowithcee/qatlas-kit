#!/bin/bash
# } in a comment

greet() {
  local name="${1:-world}"
  if [ -n "$name" ] && [ "$name" != "}" ]; then
    echo "hello {$name}"
  elif [ -z "$name" ]; then
    echo none
  fi
  for f in a b; do echo "$f"; done
}

function run-all {
  case "$1" in
    start) echo go ;;
    stop) echo halt ;;
    *) echo "?" ;;
  esac
  while true; do break; done
}

cleanup()
{
  rm -f /tmp/x || true
}
