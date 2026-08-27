# One-Shot Deploy — KeiRouter di VPS

Instal lengkap keirouter (hardening, Docker, theme godentopup, cache semantic, rate limit, kompresi token, reverse proxy + SSL) hanya dengan **satu perintah**. Tanpa agent, tanpa langkah manual berulang.

Script: [`setup.sh`](../setup.sh)

---

## Cara Pakai

### 1. VPS baru (Ubuntu 22.04 / 24.04 LTS, minimal 2 vCPU / 2 GB)

Login sebagai root, lalu:

```bash
curl -fsSL https://raw.githubusercontent.com/godencreative-alt/keirouter-ai/main/setup.sh | bash
```

### 2. Dengan variabel (disarankan)

```bash
curl -fsSL https://raw.githubusercontent.com/godencreative-alt/keirouter-ai/main/setup.sh | \
  DOMAIN=api.godentopup.com \
  SSH_PUBKEY="ssh-ed25519 AAAA... your-key" \
  MASTER_KEY="$(openssl rand -base64 32)" \
  bash
```

### 3. Eksekusi langsung dari file (jika sudah download)

```bash
bash setup.sh
```

> Script **idempotent** — aman di-run ulang. Komponen yang sudah ada akan di-skip.

---

## Variabel

| Variabel | Default | Keterangan |
|---|---|---|
| `DOMAIN` | `api.godentopup.com` | Domain untuk keirouter (dipakai nginx + SSL) |
| `SSH_PUBKEY` | *(kosong)* | Public key SSH untuk user `deployer`. Kosong = login password |
| `MASTER_KEY` | *auto-generate* | Base64 32-byte key enkripsi credential. **Wajib disimpan** |
| `KEIROUTER_IMAGE` | `keirouter:local` | Tag image Docker |
| `SKIP_BUILD` | `0` | `1` = skip build jika image sudah ada |

---

## Yang Otomatis Dikonfigurasi

| # | Komponen | Detail |
|---|---|---|
| 1 | **System hardening** | UFW (hanya 22/80/443), fail2ban (sshd), auto-update, user `deployer` + sudo, SSH root/password dimatikan |
| 2 | **Docker + Compose** | docker-ce, docker-compose-plugin |
| 3 | **Build image** | Clone repo → apply theme godentopup (biru `#2563eb` + indigo `#4f46e5`, font Figtree/Poppins) → build image |
| 4 | **KeiRouter deploy** | `127.0.0.1:20180`, volume persist, rate limit 600 RPM / 200k TPM / 50 concurrent, max 200 concurrent request |
| 5 | **Cache semantic** | Ollama + `all-minilm` (embedding lokal, 46 MB) — hemat token 30-60% untuk pertanyaan berulang |
| 6 | **Kompresi token** | RTK `aggressive` (input) + Terse `light` (output) — kualitas terjaga |
| 7 | **Nginx proxy** | Reverse proxy `DOMAIN` → keirouter, dukungan SSE, `client_max_body_size 64m` |

---

## Langkah Manual Tersisa (hanya SSL)

Script memakai HTTP dulu jika belum ada sertifikat. Setelah selesai:

**1. Buat Origin Certificate di Cloudflare**
- Dashboard → **SSL/TLS → Origin Server → Create Certificate**
- Hostname: `api.godentopup.com`
- Format: **PEM** → Create

**2. Tempel cert di server**

```bash
sudo tee /etc/nginx/ssl/origin.crt > /dev/null <<'CERT'
-----BEGIN CERTIFICATE-----
(paste di sini)
-----END CERTIFICATE-----
CERT

sudo tee /etc/nginx/ssl/origin.key > /dev/null <<'KEY'
-----BEGIN PRIVATE KEY-----
(paste di sini)
-----END PRIVATE KEY-----
KEY

sudo chmod 644 /etc/nginx/ssl/origin.crt
sudo chmod 600 /etc/nginx/ssl/origin.key
sudo nginx -t && sudo systemctl reload nginx
```

**3. Cloudflare SSL/TLS** → set mode **Full** (bukan Flexible / Full strict).

---

## Verifikasi

```bash
# Server sehat
curl http://127.0.0.1:20180/healthz        # → {"status":"ok"}

# Via domain (setelah SSL)
curl https://api.godentopup.com/healthz     # → {"status":"ok"}

# Cache semantic aktif
docker compose -f /opt/keirouter/docker-compose.yml logs keirouter | grep embedder
# → "semantic cache: API embedder"
```

---

## Login Dashboard

| Item | Nilai |
|---|---|
| URL | `https://api.godentopup.com` |
| Password awal | `keirouter` *(ganti di login pertama)* |

Buat API key buyer: Dashboard → **Keys**. Klien mengarah ke:
- **Base URL:** `https://api.godentopup.com/v1`
- **API Key:** `kr_...`

---

## Tuning Setelah Instal

Semua lewat dashboard → **Settings**:

| Tujuan | Lokasi | Setelan |
|---|---|---|
| Kompresi token | Settings → Token Saving | RTK `aggressive`, Terse `light`, Caveman/Ponytail off |
| Rate limit key | Keys / Plans | Atur RPM/TPM per key atau plan |
| Budget | Plans | Hard limit USD/token per key |
| Guardrails | Guardrails | PII, injection, toxicity — global → key |

---

## Update KeiRouter

```bash
cd /opt/keirouter-src
git pull
docker build -t keirouter:local -f deploy/Dockerfile .
cd /opt/keirouter && docker compose up -d
```

> Atau jalankan ulang `setup.sh` (script hanya membangun ulang jika image belum ada — untuk paksa rebuild: `SKIP_BUILD=0` + `docker rmi keirouter:local`).

---

## Backup & Recovery

### Backup data

```bash
# Data (SQLite + kunci) ada di volume Docker:
docker run --rm -v keirouter-data:/data -v "$PWD":/backup alpine tar czf /backup/keirouter-data-$(date +%F).tar.gz -C /data .
```

### Master Key

`/opt/keirouter/.env` berisi `KEIROUTER_MASTER_KEY`. **Salin ke tempat aman.** Tanpa key ini, credential provider terenkripsi tidak bisa dipulihkan.

### Suspended / VPS baru

1. VPS baru → jalankan `setup.sh` (1 perintah)
2. Restore backup data ke volume `keirouter-data`
3. Paste Origin Certificate → reload nginx
4. Selesai.

---

## Troubleshooting

| Gejala | Solusi |
|---|---|
| `521` di Cloudflare | SSL mode harus **Full**, bukan Flexible/Strict |
| Redirect loop (Flexible) | Ganti ke **Full** + pasang Origin Certificate |
| Cache tak semantic | `docker compose logs keirouter` cek `embedder`; pastikan Ollama jalan (`systemctl status ollama`) |
| Rate limit terasa sempit | Naikkan di compose (`KEIROUTER_LIMITS__DEFAULT_RPM`) atau buat Plan |
| Dashboard cookie hilang | Pastikan `KEIROUTER_SECURITY__TRUST_FORWARDED_HEADERS=true` + nginx set `X-Forwarded-Proto https` |
