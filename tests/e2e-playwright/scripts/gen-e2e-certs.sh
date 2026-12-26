#!/usr/bin/env bash
# Generates a throwaway CA + server certificate for the HTTPS e2e stack
# (docker-compose.yml + docker-compose.e2e.yml, gateway on :8443).
#
# The certificate covers the two cross-site host families used by the Playwright suite:
#   - app.example.com   (app host)
#   - u.example.net     (bare artefact domain)
#   - *.u.example.net   (per-artefact origins <uuid>.u.example.net)
#
# Everything is local-only: the files are gitignored and never trusted outside this stack.
# Idempotent: if a valid server certificate with more than one day left already exists,
# nothing is regenerated.
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../../.." && pwd)"
OUT_DIR="$REPO_ROOT/deploy/nginx/e2e-certs"

DAYS=30
CA_KEY="$OUT_DIR/ca.key"
CA_CRT="$OUT_DIR/ca.crt"
SERVER_KEY="$OUT_DIR/server.key"
SERVER_CRT="$OUT_DIR/server.crt"
SERVER_CSR="$OUT_DIR/server.csr"
EXT_FILE="$OUT_DIR/server.ext"

mkdir -p "$OUT_DIR"

if [[ -f "$SERVER_CRT" && -f "$SERVER_KEY" && -f "$CA_CRT" ]] \
  && openssl x509 -checkend 86400 -noout -in "$SERVER_CRT" >/dev/null 2>&1; then
  echo "e2e certs already present and valid for more than 1 day in $OUT_DIR"
  chmod 600 "$CA_KEY"
  chmod 644 "$CA_CRT" "$SERVER_CRT" "$SERVER_KEY"
  exit 0
fi

echo "Generating throwaway e2e CA and server certificate in $OUT_DIR"

# CA (used only to sign this server certificate).
openssl req -x509 -newkey rsa:2048 -nodes -sha256 \
  -keyout "$CA_KEY" -out "$CA_CRT" -days "$DAYS" \
  -subj "/CN=Capsilo E2E CA" \
  -addext "basicConstraints=critical,CA:TRUE" \
  -addext "keyUsage=critical,keyCertSign,cRLSign" >/dev/null 2>&1

# Server key + CSR.
openssl req -newkey rsa:2048 -nodes -sha256 \
  -keyout "$SERVER_KEY" -out "$SERVER_CSR" \
  -subj "/CN=app.example.com" >/dev/null 2>&1

cat > "$EXT_FILE" <<'EOF'
basicConstraints=critical,CA:FALSE
keyUsage=critical,digitalSignature,keyEncipherment
extendedKeyUsage=serverAuth
subjectAltName=DNS:app.example.com,DNS:u.example.net,DNS:*.u.example.net
EOF

# Sign the server cert with the throwaway CA.
openssl x509 -req -sha256 \
  -in "$SERVER_CSR" -CA "$CA_CRT" -CAkey "$CA_KEY" -CAcreateserial \
  -out "$SERVER_CRT" -days "$DAYS" -extfile "$EXT_FILE" >/dev/null 2>&1

rm -f "$SERVER_CSR" "$EXT_FILE"

# nginx runs as an unprivileged user inside the container and must read server cert/key.
# Keep the throwaway CA private key owner-only.
chmod 600 "$CA_KEY"
chmod 644 "$CA_CRT" "$SERVER_CRT" "$SERVER_KEY"

echo "Done: $SERVER_CRT"
echo "SANs: DNS:app.example.com, DNS:u.example.net, DNS:*.u.example.net"
