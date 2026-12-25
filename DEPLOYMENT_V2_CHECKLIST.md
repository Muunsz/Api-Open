# Panduan & Checklist Deployment Api-Open (UI Terbaru + V2 Go & Rust)

Dokumen ini merangkum seluruh persiapan di **Supabase**, **Backend Go (`apps/api-go`)**, **Vercel (`apps/web`)**, **GitHub**, serta alasan teknis arsitektur **V2 (Go + Rust)**.

---

## 1. Kenapa Pindah dari NestJS Serverless ke Go + Rust?

### Masalah di Setup V1 (NestJS + Prisma di Vercel Serverless)
- **Cold Start:** Setiap instance serverless baru harus booting Node.js, inisialisasi modul NestJS, dan menjalankan `this.$connect()` pada `PrismaClient`.
- **DB Connection Exhaustion:** Hit paralel memicu banyak instance/koneksi Prisma sekaligus ke PostgreSQL. Tanpa Connection Pooler, DB cepat menolak koneksi (*too many clients* / timeout).
- **Batas Concurrency & Timeout Serverless:** Endpoint proxy (`/api/proxy/execute`) dan traffic paralel cepat menumpuk di batas eksekusi serverless.

### Keunggulan V2
- **Backend Go (`apps/api-go` — Gin + GORM):**
  - Tanpa cold start (jika dijalankan di server persistent), goroutine ringan, dan konsumsi RAM kecil.
  - Connection pool terpusat (`SetMaxIdleConns(5)`, `SetMaxOpenConns(25)`, `SetConnMaxLifetime(30m)`), sehingga ratusan hit paralel tetap hemat koneksi ke PostgreSQL.
- **Desktop Rust (`apps/desktop-rust` — Tauri v2):**
  - Ukuran installer & RAM jauh lebih kecil dari Electron (memakai WebView bawaan OS).
  - Startup instan & eksekusi native (`tokio` + `serde_json`).
  - Hit API target langsung dari mesin lokal via `reqwest` (`rustls-tls`) — bebas CORS, bebas antrean/proxy cloud, dan cocok untuk `localhost` maupun API internal.

---

## 2. Checklist Supabase (Tidak Perlu Migrasi Ulang)

V2 (`apps/api-go`) memakai schema PostgreSQL dan Auth project yang sama dengan V1.

- [ ] **Database Connection Pooler:** Ambil connection string **Transaction/Session Pooler** (port `6543`) untuk `DATABASE_URL` agar koneksi stabil saat traffic tinggi.
- [ ] **Authentication → URL Configuration:** Pastikan **Site URL** dan **Redirect URLs** sudah memuat:
  - URL production web Vercel Anda (mis. `https://<domain-web-anda>.vercel.app`)
  - `apiopen://auth/callback` (untuk OAuth Desktop App)
- [ ] **Authentication → Providers:** Pastikan provider OAuth yang dipakai (**Google**, **GitHub**, **Discord**) berstatus aktif.

---

## 3. Checklist Hosting Backend Go (`apps/api-go`)

Deploy folder `apps/api-go` ke hosting persistent (**Railway**, **Render**, **Fly.io**, **Cloud Run**, atau **VPS** — hindari serverless cold-start).

- [ ] **Build Command:**
  ```bash
  go build -o api-go ./cmd/server
  ```
- [ ] **Start Command:**
  ```bash
  ./api-go
  ```
- [ ] **Environment Variables:**

| Variable | Keterangan |
| :--- | :--- |
| `DATABASE_URL` | PostgreSQL connection string dari Supabase (disarankan pakai Pooler URI) |
| `SUPABASE_URL` | `https://rwhzossfbnpnxwbcgoxf.supabase.co` |
| `SUPABASE_ANON_KEY` | Anon/publishable key Supabase |
| `SUPABASE_SERVICE_ROLE_KEY` | Service role key Supabase (untuk admin verify email, reset password, delete account) |
| `ADMIN_USERNAME` | Username login Admin Backpanel (opsional, default `admin`) |
| `ADMIN_PASSWORD` | Password login Admin Backpanel (wajib diganti di production, default `admin123`) |
| `ADMIN_PANEL_SECRET` | Secret penandatangan token admin (opsional, default mengikuti `ADMIN_PASSWORD`) |
| `PORT` | Port server (otomatis dari platform atau default `3000`) |

---

## 4. Checklist Vercel Frontend (`apps/web`)

- [ ] **Jika masih memakai Backend V1 (`apps/api`):** Tidak ada env yang perlu diubah; push ke `main` otomatis memperbarui UI web.
- [ ] **Jika beralih ke Backend V2 (`apps/api-go`):**
  1. Buka **Vercel → Project Settings → Environment Variables**.
  2. Ubah `VITE_API_BASE_URL` menjadi `https://<domain-backend-go-anda>/api`.
  3. Pastikan `VITE_SUPABASE_URL` dan `VITE_SUPABASE_ANON_KEY` tetap sama.
  4. Lakukan **Redeploy** agar bundle web mengarah ke server Go.
- [ ] *(Opsional Desktop Build)* Update juga `VITE_API_BASE_URL` di `apps/web/.env` sebelum build bundle desktop.

---

## 5. Checklist GitHub & CI/CD

- [ ] **Commit & Push ke `main`:** Seluruh update UI (`apps/web`) serta V2 (`apps/api-go`, `apps/desktop-rust`) masuk ke repository.
- [ ] **Workflow Otomatis yang Berjalan:**
  - `ci.yml` — Cek build V1 (`apps/api` & `apps/web`).
  - `v2-go-rust.yml` — Cek `go test` / `go build` (`apps/api-go`) dan `cargo check` (`apps/desktop-rust` di `ubuntu-latest`).
  - `desktop-release.yml` — Berjalan saat push tag release (`v*`).
- [ ] **Asset Release untuk Download Rust App (V2):**
  Agar tombol **Download Rust App (V2)** di `DownloadAppDialog.vue` langsung mengunduh installer, pastikan release GitHub menyertakan asset dengan nama:
  - `Api-Open-Rust-Windows.exe`
  - `Api-Open-Rust-macOS.dmg`
  - `Api-Open-Rust-Linux.AppImage`

---

## 6. Perintah Eksekusi Cepat (Lokal & Git)

```powershell
# 1. Verifikasi build Web
$env:NODE_OPTIONS='--max-old-space-size=4096'; $env:VITE_BASE_PATH='./'; npm run build:web

# 2. Verifikasi Backend Go (opsional di lokal jika Go terpasang)
cd apps/api-go; go test ./...; go build -o api-go ./cmd/server; cd ../..

# 3. Verifikasi Desktop Rust (opsional di lokal jika Cargo/Rust terpasang)
cd apps/desktop-rust; cargo check; cd ../..

# 4. Push ke GitHub main
git add -A
git commit -m "chore: update UI, V2 Go + Rust, and deployment checklist"
git push origin main

# 5. (Opsional) Trigger release installer Desktop via tag
git tag v2.0.0
git push origin v2.0.0
```
