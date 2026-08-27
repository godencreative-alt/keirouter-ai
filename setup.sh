#!/usr/bin/env bash
# =============================================================================
# KeiRouter AI — Full VPS Setup Script
# =============================================================================
# One-command setup for a production-ready KeiRouter instance.
# Idempotent — safe to re-run on a fresh VPS after suspend.
#
# Usage:
#   1. Set variables below (domain, keys, master key) or via env vars.
#   2. Run:  bash setup.sh
#   3. Paste Cloudflare Origin Certificate when prompted (or skip for HTTP).
#
# Environment variables (all optional):
#   DOMAIN         — e.g. api.godentopup.com  (default: api.godentopup.com)
#   SSH_PUBKEY     — public key for deployer user
#   MASTER_KEY     — 32-byte base64 master key (default: auto-generate)
#   KEIROUTER_IMAGE— Docker image to use    (default: keirouter:local)
#   SKIP_BUILD     — set to 1 to skip Docker build (use existing image)
# =============================================================================
set -euo pipefail

# ── Config ──────────────────────────────────────────────────────────────────
DOMAIN="${DOMAIN:-api.godentopup.com}"
SSH_PUBKEY="${SSH_PUBKEY:-}"
MASTER_KEY="${MASTER_KEY:-}"
KEIROUTER_IMAGE="${KEIROUTER_IMAGE:-keirouter:local}"
SKIP_BUILD="${SKIP_BUILD:-0}"

GIT_REPO="https://github.com/godencreative-alt/keirouter-ai.git"
EMBED_MODEL="all-minilm:latest"

# Colors
GREEN='\033[0;32m'; YELLOW='\033[1;33m'; CYAN='\033[0;36m'; RED='\033[0;31m'; NC='\033[0m'

log()  { echo -e "${GREEN}[✓]${NC} $1"; }
warn() { echo -e "${YELLOW}[!]${NC} $1"; }
info() { echo -e "${CYAN}[i]${NC} $1"; }
err()  { echo -e "${RED}[✗]${NC} $1"; }

# ── Pre-flight checks ───────────────────────────────────────────────────────
if [ "$(id -u)" -eq 0 ]; then
  warn "Running as root. A deployer user will be created for day-to-day ops."
fi

if [ -z "$SSH_PUBKEY" ]; then
  info "SSH_PUBKEY not set. deployer user will be created with password auth."
  warn "Set SSH_PUBKEY for key-based SSH access."
fi

if [ -z "$MASTER_KEY" ]; then
  MASTER_KEY=$(openssl rand -base64 32)
  info "Auto-generated MASTER_KEY: $MASTER_KEY"
  warn "Save this key! Losing it = unrecoverable encrypted credentials."
fi

# ── 1. System hardening ─────────────────────────────────────────────────────
step_system() {
  echo -e "\n${CYAN}═══ System hardening ═══${NC}"

  # Unattended-upgrades
  export DEBIAN_FRONTEND=noninteractive
  apt-get update -qq
  apt-get install -y -qq unattended-upgrades ufw fail2ban curl wget git openssl ca-certificates >/dev/null

  # Create deployer user
  if ! id deployer &>/dev/null; then
    useradd -m -s /bin/bash -G sudo deployer
    echo "deployer ALL=(ALL) NOPASSWD:ALL" > /etc/sudoers.d/deployer
    log "deployer user created"
  fi

  if [ -n "$SSH_PUBKEY" ]; then
    mkdir -p /home/deployer/.ssh /root/.ssh
    echo "$SSH_PUBKEY" >> /home/deployer/.ssh/authorized_keys
    echo "$SSH_PUBKEY" >> /root/.ssh/authorized_keys
    chmod 700 /home/deployer/.ssh /root/.ssh
    chmod 600 /home/deployer/.ssh/authorized_keys /root/.ssh/authorized_keys
    chown -R deployer:deployer /home/deployer/.ssh
    log "SSH public key installed"
  fi

  # SSH hardening
  cat > /etc/ssh/sshd_config.d/90-hardening.conf <<'SSH'
PermitRootLogin no
PasswordAuthentication no
KbdInteractiveAuthentication no
PubkeyAuthentication yes
MaxAuthTries 3
LoginGraceTime 30
SSH
  chmod 600 /etc/ssh/sshd_config.d/90-hardening.conf
  sshd -t && systemctl restart ssh
  log "SSH hardened (root+password login disabled)"

  # UFW
  ufw --force reset >/dev/null 2>&1 || true
  ufw default deny incoming >/dev/null
  ufw default allow outgoing >/dev/null
  ufw allow 22/tcp comment 'SSH'
  ufw allow 80/tcp comment 'HTTP'
  ufw allow 443/tcp comment 'HTTPS'
  ufw --force enable >/dev/null
  log "UFW active: ports 22, 80, 443 only"

  # fail2ban
  cat > /etc/fail2ban/jail.d/sshd.local <<'F2B'
[sshd]
enabled = true
backend = systemd
maxretry = 5
bantime = 3600
F2B
  systemctl enable --now fail2ban >/dev/null 2>&1 || true
  systemctl restart fail2ban
  log "fail2ban active (sshd jail)"
}

# ── 2. Docker ────────────────────────────────────────────────────────────────
step_docker() {
  echo -e "\n${CYAN}═══ Docker ═══${NC}"
  if command -v docker &>/dev/null; then
    log "Docker already installed: $(docker --version)"
    return
  fi
  install -m 0755 -d /etc/apt/keyrings
  curl -fsSL https://download.docker.com/linux/ubuntu/gpg | gpg --dearmor -o /etc/apt/keyrings/docker.gpg
  echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.gpg] https://download.docker.com/linux/ubuntu $(. /etc/os-release && echo $VERSION_CODENAME) stable" > /etc/apt/sources.list.d/docker.list
  apt-get update -qq
  apt-get install -y -qq docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin >/dev/null
  usermod -aG docker deployer
  systemctl enable --now docker
  log "Docker installed: $(docker --version)"
}

# ── 3. Build keirouter image ─────────────────────────────────────────────────
step_build() {
  echo -e "\n${CYAN}═══ KeiRouter build ═══${NC}"

  if [ "$SKIP_BUILD" = "1" ] && docker image inspect "$KEIROUTER_IMAGE" &>/dev/null; then
    log "Skipping build (SKIP_BUILD=1 + image exists)"
    return
  fi

  if docker image inspect "$KEIROUTER_IMAGE" &>/dev/null; then
    log "Image already exists: $KEIROUTER_IMAGE"
    return
  fi

  SRC="/opt/keirouter-src"
  if [ ! -d "$SRC" ]; then
    mkdir -p "$SRC"
    git clone --depth 1 "$GIT_REPO" "$SRC"
    log "Repo cloned"
  fi

  cd "$SRC"
  # Apply godentopup theme patches (inline — no external patch file needed)
  # branding.go: default palette → godentopup
  sed -i 's/"sage-terra"/"godentopup"/g' backend/internal/gateway/branding.go

  # palettes.ts: add godentopup palette as first entry
  cat > /tmp/palette_patch.py <<'PYTHON'
import re
with open("frontend/src/lib/palettes.ts") as f:
  c = f.read()
old = "export const PALETTES: PaletteDefinition[] = ["
new = old + """
  {
    id: "godentopup",
    name: "GodenTopUp",
    description: "Vibrant blue with indigo.",
    accent: "#2563eb",
    secondary: "#4f46e5",
  },"""
c = c.replace(old, new, 1)
with open("frontend/src/lib/palettes.ts","w") as f:
  f.write(c)
PYTHON
  python3 /tmp/palette_patch.py
  rm -f /tmp/palette_patch.py

  # index.css: font + color scheme
  sed -i 's|family=DM+Sans:ital,opsz,wght@0,9..40,400;0,9..40,500;0,9..40,600;0,9..40,700;1,9..40,400;1,9..40,500|family=Figtree:wght@400;500;600;700;800;900&family=Poppins:wght@400;500;600;700;800|' frontend/src/index.css
  sed -i 's|--font-sans: "DM Sans"|--font-sans: "Figtree"|' frontend/src/index.css
  sed -i 's|--font-mono: "JetBrains Mono"|--font-display: "Poppins", ui-sans-serif, system-ui, -apple-system, sans-serif;\n  --font-mono: "JetBrains Mono"|' frontend/src/index.css
  sed -i 's|font-family: var(--font-sans);|font-family: var(--font-display);|' frontend/src/index.css

  # Accent: blue scale
  sed -i 's|--color-accent-50: #f4f5f0;|--color-accent-50: #eff6ff;|' frontend/src/index.css
  sed -i 's|--color-accent-100: #e2e5d8;|--color-accent-100: #dbeafe;|' frontend/src/index.css
  sed -i 's|--color-accent-200: #c5cab2;|--color-accent-200: #bfdbfe;|' frontend/src/index.css
  sed -i 's|--color-accent-300: #a3ab87;|--color-accent-300: #93c5fd;|' frontend/src/index.css
  sed -i 's|--color-accent-400: #848d66;|--color-accent-400: #60a5fa;|' frontend/src/index.css
  sed -i 's|--color-accent-500: #6a7450;|--color-accent-500: #3b82f6;|' frontend/src/index.css
  sed -i 's|--color-accent-600: #5d6745;|--color-accent-600: #2563eb;|' frontend/src/index.css
  sed -i 's|--color-accent-700: #4b5338;|--color-accent-700: #1d4ed8;|' frontend/src/index.css
  sed -i 's|--color-accent-800: #3a412d;|--color-accent-800: #1e40af;|' frontend/src/index.css
  sed -i 's|--color-accent-900: #2c3224;|--color-accent-900: #1e3a8a;|' frontend/src/index.css

  # Secondary: indigo scale
  sed -i 's|--color-secondary-50: #fdf5f2;|--color-secondary-50: #eef2ff;|' frontend/src/index.css
  sed -i 's|--color-secondary-100: #fae7df;|--color-secondary-100: #e0e7ff;|' frontend/src/index.css
  sed -i 's|--color-secondary-200: #f3cab7;|--color-secondary-200: #c7d2fe;|' frontend/src/index.css
  sed -i 's|--color-secondary-300: #e9aa8d;|--color-secondary-300: #a5b4fc;|' frontend/src/index.css
  sed -i 's|--color-secondary-400: #dc8660;|--color-secondary-400: #818cf8;|' frontend/src/index.css
  sed -i 's|--color-secondary-500: #c3603a;|--color-secondary-500: #6366f1;|' frontend/src/index.css
  sed -i 's|--color-secondary-600: #9e4b2d;|--color-secondary-600: #4f46e5;|' frontend/src/index.css
  sed -i 's|--color-secondary-700: #7e3921;|--color-secondary-700: #4338ca;|' frontend/src/index.css
  sed -i 's|--color-secondary-800: #622d1a;|--color-secondary-800: #3730a3;|' frontend/src/index.css
  sed -i 's|--color-secondary-900: #4e2517;|--color-secondary-900: #312e81;|' frontend/src/index.css

  # Semantic colors
  sed -i 's|--color-success: #5a7a5e;|--color-success: #16a34a;|' frontend/src/index.css
  sed -i 's|--color-warning: #b08a3e;|--color-warning: #d97706;|' frontend/src/index.css
  sed -i 's|--color-danger: #a84844;|--color-danger: #dc2626;|' frontend/src/index.css
  sed -i 's|--color-info: #5b8fa8;|--color-info: #2563eb;|' frontend/src/index.css

  # BrandingContext.tsx, api.ts, Settings.tsx defaults
  for f in frontend/src/contexts/BrandingContext.tsx frontend/src/lib/api.ts frontend/src/pages/Settings.tsx; do
    sed -i 's/"sage-terra"/"godentopup"/g' "$f"
  done

  log "Theme patches applied"

  # Build Docker image
  docker build -t "$KEIROUTER_IMAGE" -f deploy/Dockerfile --build-arg VERSION="keirouter-ai" .
  log "Docker image built: $KEIROUTER_IMAGE"
}

# ── 4. Deploy keirouter ──────────────────────────────────────────────────────
step_deploy() {
  echo -e "\n${CYAN}═══ Deploy keirouter ═══${NC}"
  mkdir -p /opt/keirouter

  # .env
  cat > /opt/keirouter/.env <<ENV
KEIROUTER_MASTER_KEY=$MASTER_KEY
KEIROUTER_TRUST_FORWARDED_HEADERS=true
KEIROUTER_LOG_FORMAT=json
ENV
  chmod 600 /opt/keirouter/.env

  # docker-compose.yml
  cat > /opt/keirouter/docker-compose.yml <<COMPOSE
name: keirouter

services:
  keirouter:
    image: $KEIROUTER_IMAGE
    restart: unless-stopped
    ports:
      - "127.0.0.1:20180:20180"
    extra_hosts:
      - "host.docker.internal:host-gateway"
    volumes:
      - keirouter-data:/data
    environment:
      KEIROUTER_DATA__DIR: /data
      KEIROUTER_SERVER__HOST: 0.0.0.0
      KEIROUTER_SERVER__PORT: 20180
      KEIROUTER_SERVER__MAX_CONCURRENT_REQUESTS: "200"
      KEIROUTER_SECURITY__BIND_LOOPBACK_ONLY: "false"
      KEIROUTER_SECURITY__TRUST_FORWARDED_HEADERS: \${KEIROUTER_TRUST_FORWARDED_HEADERS:-true}
      KEIROUTER_SECURITY__MASTER_KEY: \${KEIROUTER_MASTER_KEY:-}
      KEIROUTER_LOG__FORMAT: \${KEIROUTER_LOG_FORMAT:-json}

      KEIROUTER_LIMITS__ENABLED: "true"
      KEIROUTER_LIMITS__BACKEND: memory
      KEIROUTER_LIMITS__DEFAULT_RPM: "600"
      KEIROUTER_LIMITS__DEFAULT_TPM: "200000"
      KEIROUTER_LIMITS__DEFAULT_CONCURRENCY: "50"
      KEIROUTER_LIMITS__WINDOW: 1m
      KEIROUTER_LIMITS__CLEANUP_INTERVAL: 1m

      KEIROUTER_CACHE__ENABLED: "true"
      KEIROUTER_CACHE__BACKEND: memory
      KEIROUTER_CACHE__TTL: 1h
      KEIROUTER_CACHE__EMBEDDING_PROVIDER: api
      KEIROUTER_CACHE__EMBEDDING_API_URL: http://host.docker.internal:11434/v1
      KEIROUTER_CACHE__EMBEDDING_API_KEY: ollama
      KEIROUTER_CACHE__EMBEDDING_MODEL: $EMBED_MODEL
      KEIROUTER_CACHE__EMBEDDING_DIMS: "384"

volumes:
  keirouter-data:
COMPOSE

  cd /opt/keirouter
  docker compose up -d
  sleep 8
  docker compose ps
  log "KeiRouter deployed"
}

# ── 5. Ollama + embedding model ──────────────────────────────────────────────
step_ollama() {
  echo -e "\n${CYAN}═══ Ollama (semantic cache) ═══${NC}"
  if command -v ollama &>/dev/null; then
    log "Ollama already installed: $(ollama --version 2>/dev/null || true)"
  else
    curl -fsSL https://ollama.com/install.sh | sh
    log "Ollama installed"
  fi

  # Wait for Ollama to be ready
  for i in $(seq 1 10); do
    if curl -sf http://127.0.0.1:11434/api/tags >/dev/null 2>&1; then break; fi
    sleep 2
  done

  if ! ollama list 2>/dev/null | grep -q "$EMBED_MODEL"; then
    ollama pull "$EMBED_MODEL"
    log "Embedding model pulled: $EMBED_MODEL"
  fi
}

# ── 6. Nginx reverse proxy ───────────────────────────────────────────────────
step_nginx() {
  echo -e "\n${CYAN}═══ Nginx reverse proxy ═══${NC}"
  apt-get install -y -qq nginx >/dev/null 2>&1 || true

  cat > /etc/nginx/sites-available/keirouter <<NGINX
server {
    listen 80;
    listen [::]:80;
    server_name $DOMAIN;
    return 301 https://\$host\$request_uri;
}

server {
    listen 443 ssl http2;
    listen [::]:443 ssl http2;
    server_name $DOMAIN;

    ssl_certificate     /etc/nginx/ssl/origin.crt;
    ssl_certificate_key /etc/nginx/ssl/origin.key;
    ssl_protocols TLSv1.2 TLSv1.3;
    ssl_ciphers HIGH:!aNULL:!MD5;

    client_max_body_size 64m;

    location / {
        proxy_pass http://127.0.0.1:20180;
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_set_header X-Forwarded-For \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto https;
        proxy_http_version 1.1;
    }

    location ~ ^/api/.*(events|stream) {
        proxy_pass http://127.0.0.1:20180;
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_set_header X-Forwarded-For \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto https;
        proxy_http_version 1.1;
        proxy_buffering off;
        proxy_cache off;
        proxy_read_timeout 3600s;
    }
}
NGINX

  mkdir -p /etc/nginx/ssl
  ln -sf /etc/nginx/sites-available/keirouter /etc/nginx/sites-enabled/keirouter
  rm -f /etc/nginx/sites-enabled/default

  # Check if cert exists, if not — warn
  if [ -f /etc/nginx/ssl/origin.crt ] && [ -f /etc/nginx/ssl/origin.key ]; then
    nginx -t && systemctl reload nginx
    log "Nginx configured + SSL certs found"
  else
    warn "SSL certs not found at /etc/nginx/ssl/ — need manual setup"
    warn "After placing certs, run:  nginx -t && systemctl reload nginx"
    warn "See instructions below."
    # Start nginx with HTTP-only for now (no SSL)
    cat > /etc/nginx/sites-available/keirouter <<NGINX
server {
    listen 80;
    listen [::]:80;
    server_name $DOMAIN;

    client_max_body_size 64m;

    location / {
        proxy_pass http://127.0.0.1:20180;
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_set_header X-Forwarded-For \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_http_version 1.1;
    }

    location ~ ^/api/.*(events|stream) {
        proxy_pass http://127.0.0.1:20180;
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_set_header X-Forwarded-For \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_http_version 1.1;
        proxy_buffering off;
        proxy_cache off;
        proxy_read_timeout 3600s;
    }
}
NGINX
    nginx -t && systemctl enable nginx && systemctl restart nginx
    log "Nginx configured (HTTP-only — no SSL certs)"
  fi
}

# ── 7. SSL cert instructions ─────────────────────────────────────────────────
step_ssl_instructions() {
  if [ -f /etc/nginx/ssl/origin.crt ]; then
    return
  fi
  echo -e "\n${CYAN}═══ SSL setup ═══${NC}"
  cat <<'EOF'

━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
  SETUP SSL — Cloudflare Origin Certificate
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━

  1. Cloudflare Dashboard → SSL/TLS → Origin Server → Create Certificate
  2. Hostname: YOUR_DOMAIN  (e.g. api.godentopup.com)
  3. Format: PEM → Create
  4. Copy the Certificate + Private Key, then on the server:

     cat > /etc/nginx/ssl/origin.crt << 'CERT'
     (paste Certificate here)
     CERT

     cat > /etc/nginx/ssl/origin.key << 'KEY'
     (paste Private Key here)
     KEY

     chmod 644 /etc/nginx/ssl/origin.crt
     chmod 600 /etc/nginx/ssl/origin.key

  5. Re-run this script, or run:
     nginx -t && systemctl reload nginx

  6. Cloudflare SSL/TLS → set to "Full" (not Flexible, not Strict)
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
EOF
}

# ── 8. Summary ───────────────────────────────────────────────────────────────
step_summary() {
  echo -e "\n${CYAN}══════════════════════════════════════════════════════════${NC}"
  echo -e "${GREEN}  KeiRouter setup complete!${NC}"
  echo -e "${CYAN}══════════════════════════════════════════════════════════${NC}"
  echo ""
  echo -e "  Dashboard:  ${YELLOW}https://$DOMAIN${NC}  (or http://$(curl -s ifconfig.me 2>/dev/null)/)"
  echo -e "  API:        ${YELLOW}https://$DOMAIN/v1${NC}"
  echo -e "  Password:   ${YELLOW}keirouter${NC} (change on first login)"
  echo ""
  echo -e "  Master Key: ${YELLOW}$MASTER_KEY${NC}"
  echo -e "  SSH user:   ${YELLOW}deployer${NC}"
  echo -e "  Deploy dir: ${YELLOW}/opt/keirouter${NC}"
  echo -e "  Source:     ${YELLOW}/opt/keirouter-src${NC}"
  echo ""
  echo -e "  ${GREEN}Cache:${NC} semantic (Ollama $EMBED_MODEL)"
  echo -e "  ${GREEN}Limits:${NC} 600 RPM / 200k TPM / 50 concurrency per key"
  echo -e "  ${GREEN}Compress:${NC} RTK aggressive + Terse light"
  echo ""
  echo -e "  ${YELLOW}Save the Master Key somewhere safe!${NC}"
  echo -e "  ${YELLOW}SSH: ssh -i <key> deployer@$(curl -s ifconfig.me 2>/dev/null || echo '<vps-ip>')${NC}"
  echo ""
}

# ── Main ─────────────────────────────────────────────────────────────────────
main() {
  echo -e "${CYAN}══════════════════════════════════════════════════════════${NC}"
  echo -e "${CYAN}  KeiRouter AI — Full VPS Installer${NC}"
  echo -e "${CYAN}  Domain: $DOMAIN${NC}"
  echo -e "${CYAN}══════════════════════════════════════════════════════════${NC}"

  step_system
  step_docker
  step_build
  step_ollama
  step_deploy
  step_nginx
  step_ssl_instructions
  step_summary
}

main "$@"