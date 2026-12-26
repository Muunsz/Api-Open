<div align="center">
  <img src="apps/web/public/API-OPEN-LOGO.png" alt="Api-Open Logo" width="96" height="96" />

  <h1>Api-Open</h1>
  <p>
    <strong>Open-Source API Client, Testing &amp; Developer Workspace Platform</strong><br />
    Fast, modern, multi-protocol API client built with <strong>Vue 3</strong>, <strong>Go (Gin + GORM)</strong>, and <strong>Rust (Tauri v2)</strong>.
  </p>

  <p>
    <a href="https://api-open.vercel.app"><strong>Live Web App</strong></a> ·
    <a href="https://github.com/Muunsz/Api-Open/releases"><strong>Download Desktop (Rust &amp; Electron)</strong></a>
  </p>

  <p>
    <img src="https://img.shields.io/badge/Frontend-Vue%203%20%2B%20TypeScript-42b883?style=flat-square&logo=vuedotjs&logoColor=white" alt="Vue 3" />
    <img src="https://img.shields.io/badge/Backend%20V2-Go%20%2B%20Gin%20%2B%20GORM-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go" />
    <img src="https://img.shields.io/badge/Desktop%20V2-Rust%20%2B%20Tauri%20v2-DEA584?style=flat-square&logo=rust&logoColor=black" alt="Rust Tauri" />
    <img src="https://img.shields.io/badge/Database-Supabase%20PostgreSQL-3ECF8E?style=flat-square&logo=supabase&logoColor=white" alt="Supabase" />
    <img src="https://img.shields.io/badge/License-MIT-blue?style=flat-square" alt="MIT License" />
  </p>
</div>

---

<div align="center">
  <img src="apps/web/public/PAGE-API-OPEN.png" alt="Api-Open Workspace Preview" width="100%" />
</div>

---

## Overview

**Api-Open** adalah platform open-source untuk mendesain, menguji, me-mock, dan mendokumentasikan API (seperti Postman / Hoppscotch) dengan dukungan **Web Cloud** maupun **Native Desktop**.

### V1 vs V2 — Mengapa Pindah ke V2?

Proyek ini menyediakan dua generasi arsitektur dalam satu monorepo (serta branch arsip `open/v1` untuk V1 murni):

| Komponen | V1 (Legacy) | V2 (Recommended) |
| :--- | :--- | :--- |
| **Backend** | `apps/api` — NestJS + TypeScript + Prisma ORM | `apps/api-go` — Go + Gin + GORM |
| **Desktop** | `apps/desktop` — Electron (Chromium + Node.js) | `apps/desktop-rust` — Rust + Tauri v2 (OS WebView) |
| **Frontend Web** | `apps/web` — Vue 3 + TypeScript + Pinia | `apps/web` — Vue 3 + TypeScript + Pinia *(dipakai bersama)* |
| **Database & Auth** | Supabase PostgreSQL + Supabase Auth | Supabase PostgreSQL + Supabase Auth *(schema sama, tanpa migrasi ulang)* |

#### Alasan Utama Perubahan ke V2:
1. **Menghilangkan Cold Start & Connection Exhaustion (Go vs NestJS + Prisma):**
   - Pada V1 (NestJS + Prisma), saat trafik/hit paralel melonjak (misalnya Collection Runner atau Load Test), inisialisasi modul NestJS + koneksi `PrismaClient` jauh lebih berat dan rentan menghabiskan batas koneksi PostgreSQL.
   - **V2 (`apps/api-go`)** menggunakan goroutine Go yang sangat ringan, startup instan, konsumsi memori kecil, serta connection pool terpusat (`GORM` dengan `PreferSimpleProtocol: true`) yang stabil untuk Supabase Transaction Pooler.
2. **Aplikasi Desktop Jauh Lebih Ringan & Cepat (Rust Tauri v2 vs Electron):**
   - Pada V1 (Electron), aplikasi membundel Chromium & Node.js penuh sehingga ukuran installer (~170–220 MB) dan penggunaan RAM cukup besar.
   - **V2 (`apps/desktop-rust`)** memakai WebView bawaan OS sehingga ukuran installer jauh lebih kecil, penggunaan RAM hemat, startup instan, serta mampu menembak API target langsung dari mesin lokal (`reqwest` + `rustls-tls`) — bebas CORS, bebas antrean proxy cloud, dan ideal untuk `localhost` maupun API internal.
3. **100% Kompatibel dengan Data V1:**
   - Seluruh tabel database Supabase, autentikasi OAuth, koleksi, environment, dan UI Vue 3 tetap kompatibel penuh antara V1 dan V2.

---

## Key Features

### Multi-Protocol API Client
- **HTTP / REST** dengan cURL auto-import (paste perintah `curl` langsung terkonversi ke request), Query Params, Headers, Auth (Bearer, Basic, API Key, OAuth2), Multipart/JSON/Raw/GraphQL body, serta Pre-request & Test Scripts.
- **Realtime & Streaming:** **WebSocket**, **Socket.IO**, **SSE (Server-Sent Events)**, **MQTT**, **GraphQL** (termasuk schema explorer), dan **gRPC** (beserta server reflection).
- **Smooth Workspace UX:** Drag & reorder tab secara real-time mengikuti kursor (dengan auto-scroll tepi), serta **Split-Screen Workspace** (hingga 4 panel sekaligus untuk membuka Environment, Toolbox, Mock Server, atau Schemas berdampingan).

### Built-in Developer Toolbox
- **JWT Decoder:** Decode Header & Payload (`JSON` dan `Claims Breakdown` dengan konversi timestamp `iat`/`exp`/`nbf`), pewarnaan 3 segmen token, dan verifikasi signature HMAC (`HS256`, `HS384`, `HS512`) via WebCrypto.
- **JWT Encoder:** Buat & sign JWT secara real-time dengan editor JSON, helper klaim `+ iat` / `+ exp`, generator secret 256-bit acak, dan tombol *Verify in Decoder*.
- **JSON Formatter & Validator:** Pretty-print, minify, sort keys A–Z, unescape JSON string, dan validasi live.
- **JSON → TypeScript / Zod:** Generate TypeScript `interface` dan `zod` schema (beserta `z.infer`) secara instan.
- **Crypto & Encoding Utilities:** Batch UUID v4 generator, SHA-1 / SHA-256 / SHA-512 hash, URL Encode/Decode, dan Base64 / Base64URL Encode/Decode.

### Testing, Mocking & Automation
- **Mock Server & Offline Local Mock:** Buat endpoint mock per collection, atau jalankan mock lokal (`127.0.0.1:4010`) di Desktop.
- **Webhook Receiver / Bin & Proxy Recorder:** Tangkap, inspeksi, dan replay HTTP traffic secara real-time.
- **Collection Runner, Monitors & Load Test:** Jalankan skenario koleksi berantai, jadwal monitor, dan uji beban endpoint.
- **CLI Collection Runner:** Jalankan koleksi langsung dari terminal atau CI/CD.
- **Interactive Terminal (`>_ Terminal`):** Multi-tab terminal terintegrasi (`Ctrl+\``) dengan warna ANSI & pemilihan direktori kerja.
- **Native Git & Environment Sync:** Sinkronisasi koleksi (`collections/`) dan environment (`environments/`) dengan *secret masking*, switch branch, `git diff`, `git pull`, serta `commit & push`.
- **Team Collaboration & Auth:** Workspace pribadi maupun tim dengan sinkronisasi Supabase PostgreSQL, role-based access, env locking, dan OAuth (Google, GitHub, Discord).

---

## Monorepo Architecture

```text
Api-Open/
├── apps/
│   ├── web/            # Frontend (Vue 3 + TypeScript + Vite + Pinia + Element Plus)
│   ├── api-go/         # Backend V2 (Go + Gin + GORM + Vercel Serverless / Standalone)
│   ├── api/            # Backend V1 (NestJS + TypeScript + Prisma ORM)
│   ├── desktop-rust/   # Desktop V2 (Rust + Tauri v2 + Reqwest + Tokio)
│   └── desktop/        # Desktop V1 (Electron)
├── packages/
│   └── shared/         # Shared TypeScript contracts & types
├── .github/workflows/  # CI/CD (ci.yml, v2-go-rust.yml, desktop-release.yml)
└── docker-compose.yml
```

---

## Download Desktop App

Unduh installer desktop terbaru langsung dari [GitHub Releases](https://github.com/Muunsz/Api-Open/releases/latest):

| Platform | Rust (Tauri v2 — Recommended) | Electron (V1) |
| :--- | :--- | :--- |
| **Windows** (`.exe`) | [Api-Open-Rust-Windows.exe](https://github.com/Muunsz/Api-Open/releases/latest/download/Api-Open-Rust-Windows.exe) | [Api-Open-Electron-Windows.exe](https://github.com/Muunsz/Api-Open/releases/latest/download/Api-Open-Electron-Windows.exe) |
| **macOS** (`.dmg`) | [Api-Open-Rust-macOS.dmg](https://github.com/Muunsz/Api-Open/releases/latest/download/Api-Open-Rust-macOS.dmg) | [Api-Open-Electron-macOS.dmg](https://github.com/Muunsz/Api-Open/releases/latest/download/Api-Open-Electron-macOS.dmg) |
| **Linux** (`.AppImage`) | [Api-Open-Rust-Linux.AppImage](https://github.com/Muunsz/Api-Open/releases/latest/download/Api-Open-Rust-Linux.AppImage) | [Api-Open-Electron-Linux.AppImage](https://github.com/Muunsz/Api-Open/releases/latest/download/Api-Open-Electron-Linux.AppImage) |
```

---

## Quick Start (Local Development)

### Prerequisites
- **Node.js** `20+` / `22+` & **npm**
- **Go** `1.22+` *(untuk menjalankan `apps/api-go`)*
- **Rust & Cargo** *(untuk menjalankan `apps/desktop-rust`)*
- **PostgreSQL / Supabase** *(database & auth)*

### 1. Install Dependencies
```bash
npm install
```

### 2. Konfigurasi Environment
- **Frontend (`apps/web/.env`):**
  ```env
  VITE_API_BASE_URL="http://localhost:3000/api"
  VITE_SUPABASE_URL="https://<project-ref>.supabase.co"
  VITE_SUPABASE_ANON_KEY="<supabase-anon-or-publishable-key>"
  ```
- **Backend Go (`apps/api-go/.env`):**
  ```env
  DATABASE_URL="postgresql://postgres.<ref>:<password>@<host>:6543/postgres"
  SUPABASE_URL="https://<project-ref>.supabase.co"
  SUPABASE_ANON_KEY="<supabase-anon-key>"
  SUPABASE_SERVICE_ROLE_KEY="<supabase-service-role-key>"
  ADMIN_USERNAME="admin"
  ADMIN_PASSWORD="change-me"
  ADMIN_PANEL_SECRET="change-me-secret"
  PORT=3000
  ```

### 3. Jalankan Aplikasi
```bash
# Terminal 1 — Frontend Web
npm run dev:web

# Terminal 2 — Backend Go V2 (Recommended)
cd apps/api-go && go run ./cmd/server

# (Opsional) Backend NestJS V1
npm run dev:api
```

### 4. Jalankan Desktop V2 (Rust + Tauri v2)
```bash
npm run build --workspace=@api-open/shared
npm run build --workspace=@api-open/web
cd apps/desktop-rust
cargo run
```

---

## CLI Runner & Self-Hosting

### CLI Collection Runner
```bash
npm run cli -- ./path/to/collection.postman_collection.json --env ./path/to/env.postman_environment.json
```

### Self-Host dengan Docker Compose
```bash
docker compose up -d
```

### Cloud Deployment (Vercel + Supabase)
- **Frontend (`apps/web`)** & **Backend V2 (`apps/api-go`)** dapat di-deploy langsung ke **Vercel** menggunakan database & auth **Supabase PostgreSQL**.

---

## Keyboard Shortcuts

| Shortcut | Action |
| :--- | :--- |
| `Ctrl / Cmd + Enter` | Kirim request aktif |
| `Ctrl / Cmd + K` | Quick Search API |
| ``Ctrl / Cmd + ` `` | Toggle Interactive Terminal |
| `Ctrl / Cmd + Shift + C` | Toggle Console Drawer |

---

## Contributing & License

Kontribusi sangat terbuka melalui Pull Request maupun Issue di [GitHub Repository](https://github.com/Muunsz/Api-Open).

Distributed under the **MIT License**. See [LICENSE](LICENSE) for more information.
