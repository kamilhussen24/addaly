#!/usr/bin/env bash
# Addaly installer and updater. Safe to run again.
set -euo pipefail
[ "$(id -u)" -eq 0 ] || { echo "Run as root"; exit 1; }
SRC="$(cd "$(dirname "$0")" && pwd)"
DIR=/opt/addaly
mkdir -p "$DIR/data"
id addaly >/dev/null 2>&1 || useradd --system --no-create-home --shell /usr/sbin/nologin addaly
install -m 755 "$SRC/addaly" "$DIR/addaly.new"
mv -f "$DIR/addaly.new" "$DIR/addaly"
if [ ! -f "$DIR/.env" ]; then
  PW="$(head -c 24 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c 16)"
  SS="$(head -c 48 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c 40)"
  sed -e "s/^ADMIN_PASSWORD=.*/ADMIN_PASSWORD=$PW/" -e "s/^SESSION_SECRET=.*/SESSION_SECRET=$SS/" "$SRC/.env.example" > "$DIR/.env"
  echo "Admin password: $PW   (saved in $DIR/.env)"
fi
chown -R addaly:addaly "$DIR/data"
chown root:addaly "$DIR/.env"; chmod 640 "$DIR/.env"
cat > /etc/systemd/system/addaly.service <<UNIT
[Unit]
Description=Addaly chat
After=network.target

[Service]
User=addaly
WorkingDirectory=$DIR
EnvironmentFile=$DIR/.env
Environment=DATA_DIR=$DIR/data
ExecStart=$DIR/addaly
Restart=always
RestartSec=2
LimitNOFILE=65536
NoNewPrivileges=true
ProtectSystem=strict
ReadWritePaths=$DIR/data
PrivateTmp=true

[Install]
WantedBy=multi-user.target
UNIT
systemctl daemon-reload
systemctl enable addaly >/dev/null 2>&1
systemctl restart addaly
for i in 1 2 3 4 5 6 7 8 9 10; do
  if curl -fs http://127.0.0.1:8731/healthz >/dev/null; then echo "Addaly is running: $(curl -s http://127.0.0.1:8731/healthz)"; exit 0; fi
  sleep 1
done
echo "Health check failed. See: journalctl -u addaly -n 50"; exit 1
