#!/bin/sh
# Exercise the runtime and testing overlays against real instrumented subprocesses.
set -eu
script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
cd "$script_dir/../../.."
GOWORK=off go test -run '^TestRuntimeCoverage$' -count=1 -v .
