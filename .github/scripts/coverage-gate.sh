#!/bin/sh
# Fails when a gated package covers under 85 % of its statements, or shows
# no coverage at all: a package that drops out of the run must not pass in
# silence. The gated packages are composer, phpbuild, platform, and every
# internal/<package> with a commands*.go file that is no test: a feature is
# gated from the day it has a command.
#
# Prints the coverage of every package of the output it reads.
#
# The tests of internal/conventions attack this script.
#
# Usage, from the root of the repository:
#   coverage-gate.sh <file with the output of go test -cover ./...>
set -eu

# A number must read the same in any locale.
LC_ALL=C
export LC_ALL

if [ "$#" -ne 1 ] || [ ! -f "$1" ]; then
  echo "coverage-gate.sh: want one file with the output of go test -cover ./..." >&2
  exit 2
fi

gated="composer phpbuild platform"
for file in internal/*/commands*.go; do
  case "$file" in
    *_test.go) continue ;;
  esac
  # With no match, the pattern itself is the only word of the loop.
  [ -f "$file" ] || continue

  name="${file#internal/}"
  name="${name%%/*}"
  case " $gated " in
    *" $name "*) ;;
    *) gated="$gated $name" ;;
  esac
done

awk -v gated="$gated" '
  BEGIN {
    prefix = "github.com/joalvm/phpv/internal/"
    count = split(gated, names, " ")
    for (i = 1; i <= count; i++) {
      gate[prefix names[i]] = 1
    }
  }
  /coverage: / {
    pkg = ""
    for (i = 1; i <= NF; i++) {
      if ($i ~ /^github\.com\//) {
        pkg = $i
      }
    }
    if (pkg == "") {
      next
    }
    coverage = $0
    sub(/.*coverage: /, "", coverage)
    print pkg ": " coverage
    if (coverage !~ /^[0-9.]+%/) {
      next
    }
    seen[pkg] = 1
    if ((pkg in gate) && coverage + 0 < 85) {
      print "::error::" pkg " covers " coverage ", under 85%"
      failed = 1
    }
  }
  END {
    for (i = 1; i <= count; i++) {
      pkg = prefix names[i]
      if (!(pkg in seen)) {
        print "::error::" pkg " shows no coverage"
        failed = 1
      }
    }
    exit failed
  }
' <"$1"
