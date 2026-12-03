#!/usr/bin/env bash
set -euo pipefail

for service in reservation payment loyalty gateway; do
  make -C "services/$service" generate
done
paths=(services/reservation/ent services/payment/ent services/loyalty/ent
       services/gateway/internal/rest/bookings/api/generated.go
       services/gateway/internal/clients/contracts/generated.go)
while IFS= read -r path; do
  paths+=("$path")
done < <(rg --files services -g '*_mock_test.go')
git diff --exit-code -- "${paths[@]}"
if [[ -n $(git ls-files --others --exclude-standard -- "${paths[@]}") ]]; then
  echo 'Generation produced untracked files' >&2
  exit 1
fi
