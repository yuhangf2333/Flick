#!/usr/bin/env bash
# One-time hardening and setup of a fresh Debian 12 / Ubuntu 24.04 VPS for
# flick-server. Run as root from the VPS console or an SSH session:
#
#   ADMIN_USER=yuhang DOMAIN=api.example.com \
#   SSH_PUBKEY="ssh-ed25519 AAAA... you@laptop" bash setup.sh
#
# Optional: CLOUDFLARE_ONLY=1 lets only Cloudflare reach ports 80/443 (turn
# it on after the domain is proxied through Cloudflare).
#
# Keep your current session open until you have logged in again as
# ADMIN_USER with your key in a second terminal: this script turns off root
# and password logins.
set -euo pipefail

ADMIN_USER=${ADMIN_USER:?set ADMIN_USER, the login you will use instead of root}
DOMAIN=${DOMAIN:?set DOMAIN, e.g. api.example.com}
SSH_PUBKEY=${SSH_PUBKEY:?set SSH_PUBKEY to your public key (cat ~/.ssh/id_ed25519.pub)}
CLOUDFLARE_ONLY=${CLOUDFLARE_ONLY:-0}

[[ $EUID -eq 0 ]] || { echo "run as root" >&2; exit 1; }
. /etc/os-release
[[ $ID == debian || $ID == ubuntu ]] || { echo "Debian or Ubuntu only (found $ID)" >&2; exit 1; }
[[ $ADMIN_USER =~ ^[a-z_][a-z0-9_-]{0,31}$ ]] || { echo "bad ADMIN_USER" >&2; exit 1; }
[[ $SSH_PUBKEY =~ ^(ssh-ed25519|ecdsa-sha2-nistp256|ssh-rsa)\  ]] || { echo "SSH_PUBKEY does not look like a public key" >&2; exit 1; }

step() { printf '\n==> %s\n' "$*"; }
export DEBIAN_FRONTEND=noninteractive

step "Updating packages"
apt-get update -q
apt-get -y -q -o Dpkg::Options::=--force-confold full-upgrade
apt-get -y -q install ca-certificates curl gnupg ufw fail2ban unattended-upgrades \
  apt-listchanges sqlite3 rclone debian-keyring debian-archive-keyring apt-transport-https
timedatectl set-timezone UTC

step "Admin user $ADMIN_USER"
if ! id "$ADMIN_USER" >/dev/null 2>&1; then
  adduser --disabled-password --gecos "" "$ADMIN_USER"
fi
usermod -aG sudo "$ADMIN_USER"
install -d -m 700 -o "$ADMIN_USER" -g "$ADMIN_USER" "/home/$ADMIN_USER/.ssh"
keys="/home/$ADMIN_USER/.ssh/authorized_keys"
touch "$keys"
grep -qxF "$SSH_PUBKEY" "$keys" || echo "$SSH_PUBKEY" >>"$keys"
chown "$ADMIN_USER:$ADMIN_USER" "$keys"; chmod 600 "$keys"
if ! passwd -S "$ADMIN_USER" | grep -q ' P '; then
  echo "Choose a sudo password for $ADMIN_USER (used for sudo only; SSH will accept keys only):"
  passwd "$ADMIN_USER"
fi

step "SSH: keys only, no root"
cat >/etc/ssh/sshd_config.d/00-flick-hardening.conf <<CONF
PermitRootLogin no
PasswordAuthentication no
KbdInteractiveAuthentication no
PubkeyAuthentication yes
AuthenticationMethods publickey
AllowUsers $ADMIN_USER
MaxAuthTries 3
LoginGraceTime 20
X11Forwarding no
AllowAgentForwarding no
CONF
sshd -t
systemctl reload ssh 2>/dev/null || systemctl reload sshd

step "Firewall"
ufw --force reset >/dev/null
ufw default deny incoming
ufw default allow outgoing
ufw limit 22/tcp comment ssh
if [[ $CLOUDFLARE_ONLY == 1 ]]; then
  for ip in $(curl -fsS https://www.cloudflare.com/ips-v4) $(curl -fsS https://www.cloudflare.com/ips-v6); do
    ufw allow proto tcp from "$ip" to any port 80,443 comment cloudflare
  done
else
  ufw allow 80/tcp
  ufw allow 443/tcp
fi
ufw --force enable

step "fail2ban for SSH"
cat >/etc/fail2ban/jail.d/sshd.local <<'CONF'
[sshd]
enabled = true
backend = systemd
maxretry = 4
findtime = 10m
bantime = 1h
bantime.increment = true
CONF
systemctl enable --now fail2ban
systemctl restart fail2ban

step "Automatic security updates (reboot at 04:30 UTC if needed)"
cat >/etc/apt/apt.conf.d/20auto-upgrades <<'CONF'
APT::Periodic::Update-Package-Lists "1";
APT::Periodic::Unattended-Upgrade "1";
APT::Periodic::AutocleanInterval "7";
CONF
cat >/etc/apt/apt.conf.d/52flick-unattended <<'CONF'
Unattended-Upgrade::Automatic-Reboot "true";
Unattended-Upgrade::Automatic-Reboot-Time "04:30";
Unattended-Upgrade::Remove-Unused-Dependencies "true";
CONF

step "Kernel and log limits"
cat >/etc/sysctl.d/90-flick.conf <<'CONF'
net.ipv4.tcp_syncookies = 1
net.ipv4.conf.all.rp_filter = 1
net.ipv4.conf.all.accept_redirects = 0
net.ipv6.conf.all.accept_redirects = 0
net.ipv4.conf.all.send_redirects = 0
net.ipv4.conf.all.accept_source_route = 0
kernel.kptr_restrict = 2
kernel.dmesg_restrict = 1
fs.protected_hardlinks = 1
fs.protected_symlinks = 1
CONF
sysctl --system >/dev/null
mkdir -p /etc/systemd/journald.conf.d
printf '[Journal]\nSystemMaxUse=300M\n' >/etc/systemd/journald.conf.d/size.conf
systemctl restart systemd-journald
if ! swapon --show | grep -q .; then
  fallocate -l 1G /swapfile && chmod 600 /swapfile && mkswap /swapfile >/dev/null && swapon /swapfile
  echo '/swapfile none swap sw 0 0' >>/etc/fstab
fi

step "Caddy (HTTPS reverse proxy)"
if ! command -v caddy >/dev/null; then
  curl -1sLf https://dl.cloudsmith.io/public/caddy/stable/gpg.key | gpg --dearmor -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg
  curl -1sLf https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt >/etc/apt/sources.list.d/caddy-stable.list
  apt-get update -q && apt-get -y -q install caddy
fi
cf_ranges=$( (curl -fsS https://www.cloudflare.com/ips-v4; echo; curl -fsS https://www.cloudflare.com/ips-v6) | tr '\n' ' ')
cat >/etc/caddy/Caddyfile <<CONF
{
	servers {
		# Behind Cloudflare, take the visitor's address from CF-Connecting-IP.
		trusted_proxies static $cf_ranges
		client_ip_headers CF-Connecting-IP
	}
}

$DOMAIN {
	encode zstd gzip
	request_body {
		max_size 10MB
	}
	header {
		Strict-Transport-Security "max-age=31536000"
		-Server
	}
	reverse_proxy 127.0.0.1:8080 {
		header_up X-Real-IP {client_ip}
	}
}
CONF
caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile
systemctl enable caddy
systemctl reload caddy || systemctl restart caddy

step "flick service account and config"
id flick >/dev/null 2>&1 || useradd --system --home-dir /var/lib/flick --shell /usr/sbin/nologin flick
install -d -m 700 -o flick -g flick /var/lib/flick
install -d -m 700 -o root -g root /var/backups/flick
install -d -m 750 -o root -g flick /etc/flick
if [[ ! -f /etc/flick/flick.env ]]; then
  umask 027
  cat >/etc/flick/flick.env <<CONF
FLICK_ADDR=127.0.0.1:8080
FLICK_DB=/var/lib/flick/flick.db
FLICK_SECRET=$(openssl rand -hex 32)
FLICK_CLIENT_IP_HEADER=X-Real-IP
# Fill these in, then: sudo systemctl restart flick
FLICK_MAIL_FROM="刷词 <login@$DOMAIN>"
RESEND_API_KEY=
FLICK_MAIL_DAILY_LIMIT=90
GOOGLE_CLIENT_IDS=
# Optional off-site backup target for rclone, e.g. r2:flick-backups
FLICK_BACKUP_REMOTE=
CONF
  chgrp flick /etc/flick/flick.env
fi

cat >/etc/systemd/system/flick.service <<'CONF'
[Unit]
Description=Flick sync server
After=network-online.target
Wants=network-online.target

[Service]
User=flick
Group=flick
EnvironmentFile=/etc/flick/flick.env
ExecStart=/usr/local/bin/flick-server
Restart=on-failure
RestartSec=3
MemoryMax=512M
LimitNOFILE=65536

NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
PrivateDevices=yes
ReadWritePaths=/var/lib/flick
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectKernelLogs=yes
ProtectControlGroups=yes
ProtectClock=yes
ProtectHostname=yes
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX
RestrictNamespaces=yes
RestrictRealtime=yes
RestrictSUIDSGID=yes
LockPersonality=yes
MemoryDenyWriteExecute=yes
SystemCallArchitectures=native
SystemCallFilter=@system-service
SystemCallErrorNumber=EPERM
CapabilityBoundingSet=
UMask=0077

[Install]
WantedBy=multi-user.target
CONF

cat >/usr/local/sbin/flick-backup <<'CONF'
#!/usr/bin/env bash
# Daily consistent copy of the database; keeps 14 locally, uploads if configured.
set -euo pipefail
set -a; . /etc/flick/flick.env; set +a
out=/var/backups/flick/flick-$(date -u +%Y%m%d-%H%M%S).db
/usr/local/bin/flick-server backup "$out"
gzip -9 "$out"
ls -1t /var/backups/flick/flick-*.db.gz | tail -n +15 | xargs -r rm --
if [[ -n ${FLICK_BACKUP_REMOTE:-} ]]; then
  rclone copy "$out.gz" "$FLICK_BACKUP_REMOTE" --config /etc/flick/rclone.conf
fi
CONF
chmod 755 /usr/local/sbin/flick-backup
cat >/etc/systemd/system/flick-backup.service <<'CONF'
[Unit]
Description=Back up the Flick database
[Service]
Type=oneshot
ExecStart=/usr/local/sbin/flick-backup
CONF
cat >/etc/systemd/system/flick-backup.timer <<'CONF'
[Unit]
Description=Daily Flick database backup
[Timer]
OnCalendar=*-*-* 03:30:00
RandomizedDelaySec=15m
Persistent=true
[Install]
WantedBy=timers.target
CONF
systemctl daemon-reload
systemctl enable flick-backup.timer
systemctl start flick-backup.timer
[[ -x /usr/local/bin/flick-server ]] && systemctl enable flick && systemctl restart flick

cat <<DONE

Done. Next:
  1. In a NEW terminal check:  ssh $ADMIN_USER@$(hostname -I | awk '{print $1}')
     Only close this session once that works.
  2. Point DNS for $DOMAIN at this server (Cloudflare: proxied, SSL mode "Full (strict)").
  3. Fill RESEND_API_KEY and GOOGLE_CLIENT_IDS in /etc/flick/flick.env.
  4. From your computer: server/deploy/deploy.sh $ADMIN_USER@<server-ip>
DONE
