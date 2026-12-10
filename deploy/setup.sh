#!/usr/bin/env bash
# One-time setup of the Erid VM (Ubuntu 24.04 on Oracle: the AMD micro now, A1 later).
# Run on the VM as the default `ubuntu` user:  bash setup.sh
# Safe to re-run.
set -euo pipefail

echo "== packages and automatic security updates"
sudo apt-get update -q
sudo DEBIAN_FRONTEND=noninteractive apt-get upgrade -yq
sudo DEBIAN_FRONTEND=noninteractive apt-get install -yq iptables-persistent unattended-upgrades debian-keyring debian-archive-keyring apt-transport-https curl gnupg age
# Reboot by itself at 04:30 when an update needs it.
sudo tee /etc/apt/apt.conf.d/52erid-unattended >/dev/null <<'EOF'
Unattended-Upgrade::Automatic-Reboot "true";
Unattended-Upgrade::Automatic-Reboot-Time "04:30";
EOF
sudo systemctl enable --now unattended-upgrades

echo "== 2 GB swap (the free AMD VM has 1 GB of RAM)"
if ! swapon --show | grep -q /swapfile; then
  sudo fallocate -l 2G /swapfile && sudo chmod 600 /swapfile && sudo mkswap /swapfile && sudo swapon /swapfile
  grep -q '^/swapfile' /etc/fstab || echo '/swapfile none swap sw 0 0' | sudo tee -a /etc/fstab >/dev/null
fi

echo "== time sync (TOTP depends on it)"
sudo timedatectl set-ntp true

echo "== SSH: keys only, no root"
sudo tee /etc/ssh/sshd_config.d/50-erid.conf >/dev/null <<'EOF'
PasswordAuthentication no
KbdInteractiveAuthentication no
PermitRootLogin no
EOF
sudo systemctl reload ssh

echo "== host firewall: open 80, 443 (Caddy) and 41641/udp (Tailscale)"
# Oracle's Ubuntu images ship iptables rules that reject everything but SSH.
for rule in "-p tcp --dport 80" "-p tcp --dport 443" "-p udp --dport 41641"; do
  if ! sudo iptables -C INPUT $rule -m state --state NEW -j ACCEPT 2>/dev/null; then
    sudo iptables -I INPUT 5 $rule -m state --state NEW -j ACCEPT
  fi
done
sudo netfilter-persistent save

echo "== Caddy (official apt repo)"
if ! command -v caddy >/dev/null; then
  curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/gpg.key' | sudo gpg --dearmor -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg
  curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt' | sudo tee /etc/apt/sources.list.d/caddy-stable.list >/dev/null
  sudo apt-get update -q
  sudo apt-get install -yq caddy
fi

echo "== Tailscale"
if ! command -v tailscale >/dev/null; then
  curl -fsSL https://tailscale.com/install.sh | sh
fi

echo "== erid user and directories"
id erid >/dev/null 2>&1 || sudo useradd --system --home /var/lib/erid --shell /usr/sbin/nologin erid
sudo install -d -o erid -g erid -m 0750 /var/lib/erid
sudo install -d -o root -g erid -m 0750 /etc/erid

echo
echo "Done. Next:"
echo "  1. sudo tailscale up --ssh=false    (log in with the link it prints)"
echo "  2. from your Mac: make deploy HOST=<tailscale name of this VM>"
