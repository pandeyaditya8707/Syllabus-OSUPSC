# SyllabusOS — Oracle Cloud (OCI) Always Free Deployment Guide ($0/month)

Runs the full stack on a single **OCI Always Free Ampere A1 ARM VM** with:
- **100% persistent SQLite** on VM block storage (never wiped on restart)
- **Local Ollama (`gemma3:4b`)** running inside Docker on the VM's RAM/CPU (**$0 AI API bill**)
- **Caddy reverse proxy** (single-origin `/api/*` + optional automatic Let's Encrypt HTTPS)
- **Daily online SQLite backups** (`VACUUM INTO` cron at 03:00 UTC)

---

## Step 1 — Create an OCI Always Free ARM VM
1. Sign in at https://cloud.oracle.com (card is verified at signup; **not charged** on Always Free resources).
2. Go to **Compute → Instances → Create Instance**:
   - **Image**: Ubuntu 24.04 (or 22.04) Minimal aarch64
   - **Shape**: **VM.Standard.A1.Flex** (Always Free) — **2 OCPUs, 12 GB RAM** (recommended so `gemma3:4b` runs smoothly alongside Go + Next.js)
   - **Boot volume**: Default 47–50 GB (Always Free includes up to 200 GB total)
   - **SSH keys**: Download and save your private key (`oci-syllabusos.key`)
   - **Public IPv4**: Make sure **Assign a public IPv4 address** is enabled
3. Copy the VM's **Public IP Address**.

*(Tip: If you get "Out of host capacity" on Ampere A1, try another Availability Domain in the same region or retry later.)*

---

## Step 2 — Open Ports 80 & 443 in OCI VCN Security List
1. On your Instance page → click its **Subnet** → click **Default Security List**.
2. Click **Add Ingress Rules**:
   - Rule 1: Source CIDR `0.0.0.0/0`, IP Protocol `TCP`, Destination Port Range `80`
   - Rule 2: Source CIDR `0.0.0.0/0`, IP Protocol `TCP`, Destination Port Range `443`

*(Port 22 SSH is already open by default.)*

---

## Step 3 — SSH Into the VM & Run One-Command Setup
```bash
chmod 600 oci-syllabusos.key
ssh -i oci-syllabusos.key ubuntu@<YOUR_OCI_PUBLIC_IP>

git clone https://github.com/pandeyaditya8707/Syllabus-OSUPSC.git
cd Syllabus-OSUPSC
chmod +x infra/oci/setup-oci.sh
./infra/oci/setup-oci.sh
```

What `setup-oci.sh` does automatically:
1. Installs Docker Engine + Docker Compose plugin.
2. Opens ports `80` and `443` in Ubuntu's `iptables` (OCI images block them at OS level by default).
3. Auto-generates `infra/oci/.env` with your public IP and a strong random `JWT_SECRET`.
4. Builds and starts **Caddy + Next.js Frontend + Go Backend + SQLite volume + Ollama + `ollama-pull` (`gemma3:4b`)**.
5. Registers a daily **03:00 UTC** online SQLite backup cron (`/var/data/backups/`).

---

## Step 4 — Verify Deployment
```bash
# Watch initial model download (~2.5 GB, one-time)
sudo docker compose -f infra/oci/docker-compose.oci.yml logs -f ollama-pull

# Check running services
sudo docker compose -f infra/oci/docker-compose.oci.yml ps

# Verify API health
curl http://<YOUR_OCI_PUBLIC_IP>/health
curl http://<YOUR_OCI_PUBLIC_IP>/ready
```

Open `http://<YOUR_OCI_PUBLIC_IP>` in your browser, register a user, complete onboarding, and test `/assistant` (live Ollama `gemma3:4b`)!

---

## Step 5 — Optional: Enable Free Automatic HTTPS With a Domain
1. Point a DNS `A` record (e.g. `syllabusos.yourdomain.com`) to `<YOUR_OCI_PUBLIC_IP>`.
2. Edit `infra/oci/.env`:
   ```env
   SITE_ADDRESS=syllabusos.yourdomain.com
   PUBLIC_URL=https://syllabusos.yourdomain.com
   ```
3. Rebuild frontend (to bake the new `NEXT_PUBLIC_API_URL`) and restart Caddy + Backend:
   ```bash
   cd ~/Syllabus-OSUPSC/infra/oci
   sudo docker compose -f docker-compose.oci.yml --env-file .env up -d --build
   ```
Caddy provisions and auto-renews a free Let's Encrypt TLS certificate automatically.

---

## Updating Later After Pushing to GitHub
```bash
cd ~/Syllabus-OSUPSC
git pull origin main
cd infra/oci
sudo docker compose -f docker-compose.oci.yml --env-file .env up -d --build
```
Your SQLite database (`/var/data/syllabusos.db`), uploads, and downloaded Ollama models remain untouched in named Docker volumes.

## Manual SQLite Backup
```bash
sudo docker compose -f infra/oci/docker-compose.oci.yml exec backend /app/server --backup /var/data/backups/manual_$(date +%Y%m%d).db
```
