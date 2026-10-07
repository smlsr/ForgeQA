#!/usr/bin/env bash
mkdir -p out
rows=$(($(wc -l < "$VERIFIER_INPUT_EXPORT") - 1))
echo "{\"rows\": $rows}" > out/count.json
