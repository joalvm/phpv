#!/bin/sh
# Fails unless a phpv.exe carries the module version that phpv --version
# prints, as go version -m shows it: the tag of a release, or any version for
# a snapshot. A binary built without version control information shows
# (devel).
#
# Usage: check-version.sh <phpv.exe> <true|false: snapshot> <tag>
set -eu

exe="$1"
snapshot="$2"
tag="$3"

got="$(go version -m "$exe" | awk '$1 == "mod" { print $3 }')"

if [ "$snapshot" = true ]; then
  case "$got" in
    v[0-9]*) exit 0 ;;
  esac

  echo "$exe carries the module version '$got', want a version" >&2
  exit 1
fi

if [ "$got" != "$tag" ]; then
  echo "$exe carries the module version '$got', want $tag" >&2
  exit 1
fi
