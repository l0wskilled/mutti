#!/usr/bin/env bash
# Gives the CI runner's Docker daemon /24 subnets: with the default pools only about 31 networks
# fit, which limits how many e2e scenarios can run at once. Keeps the runner's other settings.
set -euo pipefail

config=/etc/docker/daemon.json
current=$(sudo cat "$config" 2>/dev/null || echo '{}')
echo "$current" | jq '. + {"default-address-pools": [{"base": "172.17.0.0/12", "size": 24}]}' | sudo tee "$config" >/dev/null
sudo systemctl restart docker
docker network ls >/dev/null
