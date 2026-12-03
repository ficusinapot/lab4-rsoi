#!/usr/bin/env bash
set -euo pipefail

variant=${1:-${VARIANT:-v2}}
deployment=${2:-${DEPLOYMENT_NAME:-loyalty}}
namespace=${3:-${NAMESPACE:-test}}
: "${GATEWAY_URL:?set GATEWAY_URL to the public Ingress URL}"

kube=(kubectl -n "$namespace")
environment=$(mktemp)
cp "$variant/postman/environment.json" "$environment"
restore=false

cleanup() {
    rm -f "$environment"
    if "$restore"; then
        "${kube[@]}" scale deployment "$deployment" --replicas=1
    fi
}
trap cleanup EXIT

run_folder() {
    newman run "$variant/postman/collection.json" --folder "$1" --delay-request 100 \
        --environment "$environment" --export-environment "$environment" \
        --env-var "baseUrl=${GATEWAY_URL%/}" --timeout-request 10000
}

run_folder success
restore=true
for step in 1 2 3 4; do
    if (( step % 2 )); then
        "${kube[@]}" scale deployment "$deployment" --replicas=0
        "${kube[@]}" wait --for=delete pod -l "app.kubernetes.io/name=$deployment" --timeout=2m
    else
        "${kube[@]}" scale deployment "$deployment" --replicas=1
        "${kube[@]}" rollout status deployment/"$deployment" --timeout=3m
    fi
    run_folder "step$step"
done
restore=false
