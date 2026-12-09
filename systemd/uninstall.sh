#!/usr/bin/env bash
set -euo pipefail

if [[ "${EUID}" -ne 0 ]]; then
  echo "error: run as root" >&2
  exit 1
fi

systemctl disable --now ud-co2s-exporter.service || true
rm -f /usr/local/bin/ud-co2s-exporter /etc/systemd/system/ud-co2s-exporter.service
systemctl daemon-reload
