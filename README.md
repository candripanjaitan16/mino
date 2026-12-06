# Mino — layanan AI lokal chanthecno

Frontend: **React + Tailwind CSS** · Backend: **Go** · Database: **SQLite (penyimpanan lokal server)** · Model: **GGUF (llama.cpp)**

Domain produksi: `https://thecnomino.chanthecno.com`
Endpoint utama: `POST https://thecnomino.chanthecno.com/chanthecno/v1/chat/completions`

## 1. Struktur folder

```
mino/
├── src/               # Frontend React + Tailwind (chat, upload gambar/dokumen, akun, API key)
├── server/            # Backend Go
│   ├── main.go        # router + util autentikasi
│   ├── handlers.go    # /chanthecno/v1/chat/completions, auth, models
│   ├── conversations.go # percakapan per akun + endpoint upload
│   ├── db/db.go       # skema SQLite (users, api_keys, conversations, messages)
│   ├── auth/auth.go   # hash password, token sesi, pembuatan API key
│   ├── model/model.go # <<< JEMBATAN KE MODEL GGUF (lihat komentar di file ini) >>>
│   └── store/store.go # penyimpanan file upload secara LOKAL di server
├── model/             # <<< LETAKKAN FILE .GGUF KAMU DI SINI >>>
├── deploy/
│   ├── mino.service   # unit systemd untuk VPS
│   └── nginx.conf     # reverse proxy thecnomino.chanthecno.com
└── .env.example       # contoh konfigurasi environment
```

## 2. Menjalankan secara lokal (development)

```bash
npm install
npm run build                      # hasil di dist/

cd server
go mod tidy
go build -o mino-server .
MINO_PORT=:8080 MINO_DATA_DIR=./data MINO_STATIC_DIR=../dist ./mino-server
# buka http://localhost:8080
```

Mode dev hot-reload: jalankan `npm run dev` (proxy `/chanthecno/*` ke :8080 sudah diset di vite.config.js).

## 3. Memasang model GGUF

1. Taruh file modelmu di folder **`model/`**, contoh: `model/mino.gguf`.
2. Install & build [llama.cpp](https://github.com/ggml-org/llama.cpp), lalu jalankan:
   ```bash
   llama-server -m model/mino.gguf --port 8081
   # dukungan GAMBAR (vision): gunakan model vision + projector
   llama-server -m model/mino.gguf --mmproj model/mmproj-F16.gguf --port 8081
   ```
3. Beri tahu server Go:
   ```bash
   export MINO_MODEL_URL=http://127.0.0.1:8081
   export MINO_MODEL_NAME=mino-gguf
   ```
   Tanda komentar `>>> PASANG MODEL DI SINI <<<` ada di `server/model/model.go`.

Catatan: dokumen `.txt/.md/.csv/.json` otomatis dibaca isinya oleh server dan dikirim sebagai teks ke model. PDF/DOCX perlu ekstraksi tambahan (TODO di `server/store/store.go`).

## 4. Cara pakai API

Registrasi membuat akun **+ satu API key otomatis** (`mino-...`).

```bash
# daftar
curl -X POST https://thecnomino.chanthecno.com/chanthecno/v1/auth/register \
  -H 'Content-Type: application/json' \
  -d '{"username":"nama","email":"a@b.com","password":"secret123"}'

# chat via API KEY
curl -X POST https://thecnomino.chanthecno.com/chanthecno/v1/chat/completions \
  -H 'Authorization: Bearer mino-xxxx' \
  -H 'Content-Type: application/json' \
  -d '{"model":"mino-gguf","messages":[{"role":"user","content":"halo mino"}]}'
```

Multimodal: kirim `content` sebagai array part `{type:"text"|"image_url"|"file"}` (image_url berupa data URL base64).

Semua endpoint (prefix `/chanthecno/v1`):

| Method | Path | Fungsi | Auth |
|---|---|---|---|
| POST | `/auth/register` | buat akun (auto API key) | publik |
| POST | `/auth/login` | login → token sesi | publik |
| GET | `/me` | info akun + daftar key | sesi |
| GET/POST `/keys`, DELETE `/keys/{id}` | kelola API key | sesi |
| GET | `/models` | daftar model | key/sesi |
| POST | `/chat/completions` | **endpoint utama** | key/sesi |
| GET/POST `/conversations`; GET/POST `/conversations/{id}/messages`; DELETE `/conversations/{id}` | riwayat per akun | sesi |
| POST | `/upload` | upload gambar/dokumen (multipart, field `file`) | sesi |
| GET | `/healthz` | status server | publik |

## 5. Pasang ke VPS

```bash
# 1. Build (di mesin lokal/deploy):
cd server && GOOS=linux GOARCH=amd64 go build -o mino-server .
npm run build   # hasil di dist/

# 2. Salin ke VPS:
scp -r server/mino-server dist deploy root@vps:/opt/mino/

# 3. Di VPS:
mkdir -p /var/lib/mino/uploads
useradd -r -s /usr/sbin/nologin mino
chown -R mino /opt/mino /var/lib/mino
cp /opt/mino/deploy/mino.service /etc/systemd/system/
systemctl daemon-reload && systemctl enable --now mino

# 4. Nginx + HTTPS:
cp /opt/mino/deploy/nginx.conf /etc/nginx/sites-available/thecnomino
ln -s /etc/nginx/sites-available/thecnomino /etc/nginx/sites-enabled/
nginx -t && systemctl reload nginx
certbot --nginx -d thecnomino.chanthecno.com   # SSL gratis Let's Encrypt

# 5. Jalankan llama-server (model GGUF) juga via systemd di port 8081.
```

Data (akun, riwayat chat, file upload) tersimpan **lokal di VPS**: `/var/lib/mino/minochanthecno.db` dan `/var/lib/mino/uploads/`. Backup = salin folder itu.

## 6. Keamanan (catatan)

- Ganti hash password SHA-256 → bcrypt/argon2 sebelum dibuka multi-user publik (`server/auth/auth.go`).
- Batasi registrasi jika ingin privat (mis. sistem invite).
- Jangan buka port 8080/8081 ke publik — akses hanya lewat nginx.
