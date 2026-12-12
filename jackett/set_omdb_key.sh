#!/bin/sh

CONF_DIR=/config/Jackett
CONF=$CONF_DIR/ServerConfig.json

mkdir -p "$CONF_DIR"

if [ ! -f "$CONF" ]; then
  printf '{\n  "Port": 9117\n}\n' > "$CONF"
fi

set_key() {
  name="$1"
  value="$2"
  [ -z "$value" ] && return 0

  if grep -q "\"$name\"" "$CONF"; then
    sed -i "s|\"$name\": *[^,]*|\"$name\": \"$value\"|" "$CONF"
  else
    sed -i "0,/{/s|{|{\n  \"$name\": \"$value\",|" "$CONF"
  fi
}

set_key OmdbApiKey "$OMDB_TOKEN"
set_key APIKey "$JACKETT_TOKEN"

chown -R abc:abc "$CONF_DIR" 2>/dev/null || true
