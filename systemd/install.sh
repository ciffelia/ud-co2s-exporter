#!/usr/bin/env bash
set -euo pipefail

if [[ "${EUID}" -ne 0 ]]; then
  echo "error: run as root" >&2
  exit 1
fi

cd "$(dirname "$0")"

install -m 0755 ../ud-co2s-exporter /usr/local/bin/ud-co2s-exporter
install -m 0644 ./ud-co2s-exporter.service /etc/systemd/system/ud-co2s-exporter.service

systemctl daemon-reload
systemctl enable --now ud-co2s-exporter.service
