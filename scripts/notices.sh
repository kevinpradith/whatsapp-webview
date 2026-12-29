#!/bin/sh
# Prints the licenses of everything that is inside WhatsApp.exe. They ask for
# their texts to go along with it.
#
#   sh scripts/notices.sh > THIRD_PARTY_NOTICES.txt
set -eu
cd "$(dirname "$0")/.."

find vendor web/vendor -iname 'LICENSE*' | sort | xargs tail -n +1 "$(go env GOROOT)/LICENSE"

# This file came from a library of its own and says so in its head.
guid=vendor/github.com/jchv/go-webview2/pkg/edge/guid.go
grep -q 'The MIT License' $guid
printf '\n==> %s <==\n' $guid
sed '/^\*\//q' $guid
