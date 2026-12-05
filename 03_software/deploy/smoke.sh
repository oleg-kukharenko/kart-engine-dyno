#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
set -euo pipefail

BASE_URL="${ROTAX_BASE_URL:-http://127.0.0.1:${HOSTD_PORT:-18080}}"
SMOKE_USER="${ROTAX_SMOKE_USER:-admin}"
SMOKE_PASS="${ROTAX_SMOKE_PASS:-admin}"
REQUIRE_AUTH="${ROTAX_SMOKE_REQUIRE_AUTH:-1}"

BASE_URL="${BASE_URL%/}"

auth_args=()
if [[ -n "${SMOKE_USER}" || -n "${SMOKE_PASS}" ]]; then
  auth_args=(-u "${SMOKE_USER}:${SMOKE_PASS}")
fi

status_code() {
  curl -ksS -o /dev/null -w "%{http_code}" "$@"
}

require_status() {
  local expected="$1"
  shift
  local actual
  actual="$(status_code "$@")"
  if [[ "${actual}" != "${expected}" ]]; then
    echo "Expected HTTP ${expected}, got ${actual}: $*" >&2
    exit 1
  fi
}

echo "ROTAX deploy smoke: ${BASE_URL}"

require_status 200 "${BASE_URL}/api/v1/health"

if [[ "${REQUIRE_AUTH}" != "0" ]]; then
  require_status 401 "${BASE_URL}/"
fi

dashboard="$(curl -ksS "${auth_args[@]}" "${BASE_URL}/")"
if ! grep -qi "ROTAX" <<<"${dashboard}"; then
  echo "Dashboard did not return expected ROTAX HTML" >&2
  exit 1
fi

status="$(curl -ksS "${auth_args[@]}" "${BASE_URL}/api/v1/status")"
if ! grep -q '"contract":"2.2"' <<<"${status}"; then
  echo "Status response does not report contract 2.2: ${status}" >&2
  exit 1
fi

require_status 200 "${auth_args[@]}" "${BASE_URL}/api/v1/audit-log"

python3 - "$BASE_URL" "$SMOKE_USER" "$SMOKE_PASS" <<'PY'
import base64
import os
import socket
import ssl
import sys
from urllib.parse import urlparse

base_url, user, password = sys.argv[1:4]
parsed = urlparse(base_url)
if parsed.scheme not in ("http", "https"):
    raise SystemExit(f"Unsupported ROTAX_BASE_URL scheme: {parsed.scheme}")

host = parsed.hostname
if not host:
    raise SystemExit("ROTAX_BASE_URL must include a host")
port = parsed.port or (443 if parsed.scheme == "https" else 80)
prefix = parsed.path.rstrip("/")
path = f"{prefix}/api/v1/ws" if prefix else "/api/v1/ws"

key = base64.b64encode(os.urandom(16)).decode("ascii")
headers = [
    f"GET {path} HTTP/1.1",
    f"Host: {parsed.netloc}",
    "Upgrade: websocket",
    "Connection: Upgrade",
    f"Sec-WebSocket-Key: {key}",
    "Sec-WebSocket-Version: 13",
]
if user or password:
    token = base64.b64encode(f"{user}:{password}".encode("utf-8")).decode("ascii")
    headers.append(f"Authorization: Basic {token}")
headers.extend(["", ""])
request = "\r\n".join(headers).encode("ascii")

with socket.create_connection((host, port), timeout=5) as raw:
    if parsed.scheme == "https":
        with ssl.create_default_context().wrap_socket(raw, server_hostname=host) as sock:
            sock.sendall(request)
            response = sock.recv(4096)
    else:
        raw.sendall(request)
        response = raw.recv(4096)

head = response.decode("iso-8859-1", errors="replace").split("\r\n", 1)[0]
if "101" not in head:
    raise SystemExit(f"WebSocket upgrade failed: {head}")
PY

echo "ROTAX deploy smoke: ok"
