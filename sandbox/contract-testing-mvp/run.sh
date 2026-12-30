#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "$0")" && pwd)"
cd "$root"

log() { printf '%s %s\n' "$(date -u +%H:%M:%S)" "$*" >&2; }

go_services=(users-service billing-service)
jvm_services=(inventory-service shipping-service orders-service)

mkdir -p out
rm -f out/*.json

log "building jvm-analyzer"
(cd tools/jvm-analyzer && mvn -q -B package)
analyzer_cp="tools/jvm-analyzer/target/jvm-analyzer-0.0.1.jar:$(cat tools/jvm-analyzer/target/classpath.txt)"

for s in "${jvm_services[@]}"; do
  log "compiling $s"
  (cd "services/$s" && mvn -q -B -DskipTests compile)
  log "analyzing $s"
  java -cp "$analyzer_cp" com.example.contract.jvm.JvmAnalyzer "services/$s" > "out/$s.json"
done

for s in "${go_services[@]}"; do
  log "building $s"
  (cd "services/$s" && go build -o /dev/null ./...)
  log "analyzing $s"
  (cd tools && go run ./cmd/go-analyzer "../services/$s") > "out/$s.json"
done

log "checking contracts"
(cd tools && go run ./cmd/contract-check ..)
