#!/usr/bin/env bash
set -euo pipefail

: "${IMAGE_PREFIX:?set IMAGE_PREFIX to the Docker Hub namespace followed by a slash}"
: "${IMAGE_TAG:?set IMAGE_TAG to the published tag}"

namespace=${NAMESPACE:-test}
kube=(kubectl -n "$namespace")
workdir=$(mktemp -d)
trap 'rm -rf "$workdir"' EXIT
umask 077

# Generate credentials only on first deploy. PostgreSQL retains them with its PVC.
if [[ -z $("${kube[@]}" get secret postgres-credentials --ignore-not-found -o name) ]]; then
    for key in POSTGRES_PASSWORD RESERVATION_PASSWORD PAYMENT_PASSWORD LOYALTY_PASSWORD; do
        printf '%s=%s\n' "$key" "$(openssl rand -hex 32)"
    done > "$workdir/postgres.env"
    "${kube[@]}" create secret generic postgres-credentials --from-env-file="$workdir/postgres.env"
fi

"${kube[@]}" create configmap postgres-init --from-file=k8s/init-db.sh --dry-run=client -o yaml |
    "${kube[@]}" apply -f -
"${kube[@]}" apply -f k8s/postgres.yaml
"${kube[@]}" rollout status statefulset/postgres --timeout=5m

for service in reservation payment loyalty gateway; do
    config=services/$service/config.docker.yaml
    cp "$config" "$workdir/config.yaml"
    ingress=false
    case $service in
        reservation) port=8070; database=reservations ;;
        payment) port=8060; database=payments ;;
        loyalty) port=8050; database=loyalties ;;
        gateway) port=8080; ingress=true ;;
    esac
    if [[ $service != gateway ]]; then
        password=$("${kube[@]}" get secret postgres-credentials \
            -o "jsonpath={.data.${service^^}_PASSWORD}" | base64 --decode)
        URL="postgres://$service:$password@reservation-db:5432/$database?sslmode=disable" \
            yq -i '.database.url = strenv(URL)' "$workdir/config.yaml"
    fi
    # Restart the pod when the mounted config changes, even with the same image tag.
    config_checksum=$(sha256sum "$workdir/config.yaml" | cut -d " " -f 1)
    "${kube[@]}" create secret generic "$service-config" \
        --from-file="$workdir/config.yaml" --dry-run=client -o yaml | "${kube[@]}" apply -f -
    helm upgrade --install "$service" helm/service --namespace "$namespace" \
        --set-string "image=${IMAGE_PREFIX}lab2-$service:$IMAGE_TAG" \
        --set-string "configSecret=$service-config" --set-string "configChecksum=$config_checksum" \
        --set "port=$port" --set "ingress.enabled=$ingress" \
        --set-string "ingress.className=${INGRESS_CLASS:-nginx}" --wait --timeout 5m
    "${kube[@]}" rollout status deployment/"$service" --timeout=5m
done
