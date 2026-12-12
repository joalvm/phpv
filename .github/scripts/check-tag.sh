#!/bin/sh
# Fails unless the tag of a release is exactly vMAJOR.MINOR.PATCH, with no
# leading zero in a number: the rule of buildinfo.IsRelease, which phpv
# self-update and install.ps1 apply to the releases they read. A tag that
# fails it would publish a latest release that phpv refuses, and a Scoop
# manifest for it. .goreleaser.yaml runs this before it builds anything, so
# the release job stops before it publishes. A snapshot publishes nothing
# and passes whatever its tag is.
#
# TestCheckTagScript in internal/buildinfo holds this script to IsRelease
# on every tag of its table.
#
# Usage: check-tag.sh <tag> <true|false: snapshot>
set -eu

# [0-9] must mean the ASCII digits, in any locale.
LC_ALL=C
export LC_ALL

tag="$1"
snapshot="$2"

case "$snapshot" in
  true) exit 0 ;;
  false) ;;
  *)
    echo "check-tag.sh: the snapshot flag is '$snapshot', want true or false" >&2
    exit 2
    ;;
esac

# number succeeds for digits with no leading zero: 0, 7 and 10, not 07 or an
# empty string.
number() {
  case "$1" in
    '' | *[!0-9]* | 0?*) return 1 ;;
  esac
}

refuse() {
  echo "the tag '$tag' is no release: want vMAJOR.MINOR.PATCH, like v0.1.0, with no leading zero" >&2
  exit 1
}

case "$tag" in
  v*.*.*) ;;
  *) refuse ;;
esac

version="${tag#v}"
major="${version%%.*}"
rest="${version#*.}"
minor="${rest%%.*}"
patch="${rest#*.}"

number "$major" && number "$minor" && number "$patch" || refuse
