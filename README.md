# Api-Open

Open-source API client & testing platform (Hoppscotch / Postman style) built with:

- **Frontend (`apps/web`)**: Vue 3 + TypeScript + Vite + Pinia + Element Plus
- **Backend (`apps/api`)**: NestJS + TypeScript + Prisma ORM
- **Shared (`packages/shared`)**: Shared TypeScript types & contracts
- **Infrastructure**: Supabase (PostgreSQL) + Vercel (Frontend)

## Quick Start

```bash
# Install all workspace dependencies
npm install

# Run frontend dev server
npm run dev:web

# Run backend dev server
npm run dev:api
```


## Fitur Terbaru & Self-Hosting

- **Interactive Terminal (`>_ Terminal`)**: Tersedia di footer kiri bawah (``Ctrl+` ``). Mendukung multi-tab, pemilihan folder kerja (`cwd`), rendering warna ANSI, dan riwayat perintah persisten (PowerShell/Bash di Electron Desktop; built-in commands di Web).
- **Native Git & Environment Sync**: Sinkronisasi koleksi (`collections/`) dan environment (`environments/`) dengan *secret masking*, switch branch, `git diff`, `git pull`, serta `commit & push` langsung dari **Git Sync** di Desktop.
- **Mock Server & Offline Local Mock**: Kelola dan uji endpoint mock per collection lewat menu `...` → **Mock Server & Endpoints**, termasuk **Offline Local Mock** (`127.0.0.1:4010`) di Desktop.
- **CLI Collection Runner**: Jalankan koleksi dari terminal / CI/CD:
  ```bash
  npm run cli -- ./path/to/collection.postman_collection.json --env ./path/to/env.postman_environment.json
  ```
- **Self-Host dengan Docker Compose**:
  ```bash
  docker compose up -d
  ```
- **Shortcut Keyboard**:
  - `Ctrl/Cmd + Enter`: Kirim request aktif
  - `Ctrl/Cmd + K`: Quick Search
  - ``Ctrl/Cmd + ` ``: Toggle Terminal
  - `Ctrl/Cmd + Shift + C`: Toggle Console
