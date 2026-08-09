#!/usr/bin/env bash
set -eu

umask 077

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
PROJECT_DIR=$(CDPATH= cd -- "$SCRIPT_DIR/.." && pwd)
OUTPUT_DIR="$PROJECT_DIR/deploy/tls"
CONFIG_DIR="$SCRIPT_DIR/pki"

if [ "${1:-}" = "--force" ]; then
  rm -rf -- "$OUTPUT_DIR"
elif [ -e "$OUTPUT_DIR" ]; then
  echo "Certificates already exist in $OUTPUT_DIR." >&2
  echo "Run $0 --force to replace this local development PKI." >&2
  exit 1
elif [ "$#" -gt 0 ]; then
  echo "Usage: $0 [--force]" >&2
  exit 2
fi

command -v openssl >/dev/null 2>&1 || {
  echo "OpenSSL is required." >&2
  exit 1
}

mkdir -p "$OUTPUT_DIR/ca" "$OUTPUT_DIR/ldap" "$OUTPUT_DIR/dappy"

openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:3072 -out "$OUTPUT_DIR/ca/root-ca.key"
openssl req -new -x509 -sha256 -days 3650 \
  -key "$OUTPUT_DIR/ca/root-ca.key" \
  -config "$CONFIG_DIR/root-ca.cnf" \
  -out "$OUTPUT_DIR/ca/root-ca.crt"

openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:3072 -out "$OUTPUT_DIR/ca/intermediate-ca.key"
openssl req -new -sha256 \
  -key "$OUTPUT_DIR/ca/intermediate-ca.key" \
  -config "$CONFIG_DIR/intermediate-ca.cnf" \
  -out "$OUTPUT_DIR/ca/intermediate-ca.csr"
openssl x509 -req -sha256 -days 3650 \
  -in "$OUTPUT_DIR/ca/intermediate-ca.csr" \
  -CA "$OUTPUT_DIR/ca/root-ca.crt" \
  -CAkey "$OUTPUT_DIR/ca/root-ca.key" \
  -CAcreateserial \
  -extfile "$CONFIG_DIR/intermediate-ca.cnf" \
  -extensions intermediate_ca \
  -out "$OUTPUT_DIR/ca/intermediate-ca.crt"

issue_server_certificate() {
  service_name=$1
  config_file=$2
  service_dir="$OUTPUT_DIR/$service_name"

  openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:3072 -out "$service_dir/tls.key"
  openssl req -new -sha256 \
    -key "$service_dir/tls.key" \
    -config "$config_file" \
    -out "$service_dir/tls.csr"
  openssl x509 -req -sha256 -days 825 \
    -in "$service_dir/tls.csr" \
    -CA "$OUTPUT_DIR/ca/intermediate-ca.crt" \
    -CAkey "$OUTPUT_DIR/ca/intermediate-ca.key" \
    -CAcreateserial \
    -extfile "$config_file" \
    -extensions server_certificate \
    -out "$service_dir/leaf.crt"
  openssl verify \
    -CAfile "$OUTPUT_DIR/ca/root-ca.crt" \
    -untrusted "$OUTPUT_DIR/ca/intermediate-ca.crt" \
    "$service_dir/leaf.crt"
  cp "$OUTPUT_DIR/ca/root-ca.crt" "$service_dir/ca.crt"
  cp "$OUTPUT_DIR/ca/intermediate-ca.crt" "$service_dir/intermediate-ca.crt"
  cp "$service_dir/leaf.crt" "$service_dir/tls.crt"
  cat "$OUTPUT_DIR/ca/intermediate-ca.crt" >> "$service_dir/tls.crt"
  rm -f -- "$service_dir/tls.csr" "$service_dir/leaf.crt"
}

issue_server_certificate ldap "$CONFIG_DIR/ldap-server.cnf"
issue_server_certificate dappy "$CONFIG_DIR/dappy-server.cnf"

cat "$OUTPUT_DIR/ca/intermediate-ca.crt" "$OUTPUT_DIR/ca/root-ca.crt" > "$OUTPUT_DIR/ca/ca-chain.crt"
rm -f -- "$OUTPUT_DIR/ca/intermediate-ca.csr" "$OUTPUT_DIR/ca/root-ca.srl" "$OUTPUT_DIR/ca/intermediate-ca.srl"

chmod 600 "$OUTPUT_DIR/ca/"*.key "$OUTPUT_DIR/ldap/tls.key" "$OUTPUT_DIR/dappy/tls.key"
chmod 644 "$OUTPUT_DIR/ca/"*.crt "$OUTPUT_DIR/ldap/"*.crt "$OUTPUT_DIR/dappy/"*.crt

echo "Development certificates created in $OUTPUT_DIR"
echo "Install this trust anchor on the host: $OUTPUT_DIR/ca/root-ca.crt"
