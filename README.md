# Relix

Relix adalah WhatsApp gateway mandiri (*self-hosted*) yang dibangun di atas [whatsmeow](https://github.com/tulir/whatsmeow). Relix menyediakan HTTP API sederhana untuk mengirim pesan, menerima pesan masuk via webhook, dan mengelola beberapa nomor WhatsApp dalam satu instance.

---

## Fitur

- **Multi-device** — satu instance bisa mengelola beberapa nomor WhatsApp sekaligus
- **Kirim pesan teks** — kirim pesan biasa atau sebagai balasan (reply) ke pesan tertentu
- **Kirim media** — kirim gambar, audio, atau dokumen dari URL maupun upload file langsung
- **Mark as read** — tandai pesan sebagai sudah dibaca
- **Cek nomor** — validasi apakah nomor terdaftar di WhatsApp sebelum kirim
- **Webhook incoming** — pesan masuk (teks & media) diteruskan ke URL yang dikonfigurasi, dengan retry otomatis
- **Webhook per-device** — tiap nomor bisa punya URL webhook berbeda
- **API Key auth** — proteksi endpoint dengan header `X-API-Key`
- **Rate limiting** — batasi jumlah request per detik untuk mencegah abuse
- **Reconnect otomatis** — device yang sudah terhubung akan otomatis reconnect saat server restart
- **Build binary** — dikompilasi jadi satu file, bisa jalan di server tanpa perlu Go

---

## Performa & Keunggulan

Relix dirancang minimalis — tidak ada browser, tidak ada runtime berat, tidak ada framework yang tidak perlu.

### Arsitektur ringan

| Aspek | Relix | Solusi berbasis Baileys (Node.js) | Solusi berbasis Puppeteer |
|-------|-------|-----------------------------------|--------------------------|
| Runtime | Tidak ada (binary tunggal) | Node.js | Node.js + Chrome |
| Memory per device (idle) | ~20–30 MB | ~100–200 MB | ~300–500 MB |
| Startup | < 1 detik | 3–10 detik | 15–30 detik (browser launch) |
| Koneksi ke WA | Langsung via WebSocket | Langsung via WebSocket | Melalui browser headless |
| Binary siap deploy | Ya | Tidak | Tidak |

### Kenapa efisien

- **Tanpa browser** — whatsmeow mengimplementasikan protokol WA Web secara langsung. Tidak ada Puppeteer, tidak ada Chrome yang perlu jalan di background.
- **Go goroutine** — setiap koneksi device dihandle oleh goroutine yang jauh lebih ringan dibanding thread OS, sehingga ratusan device bisa berjalan dalam satu proses dengan memory kecil.
- **Pure Go SQLite** — tidak butuh CGO atau server database terpisah. Database berjalan dalam proses yang sama, latensi nyaris nol.
- **Standard library HTTP** — tanpa overhead framework, request langsung diproses dengan `net/http` bawaan Go.
- **Single binary** — tidak ada dependency runtime. Copy binary ke server, langsung jalan.

### Keterbatasan saat ini

- Webhook tidak di-retry pada error 4xx (payload dianggap salah, retry percuma)
- Rate limiter bersifat global, belum per-IP
- Pesan media masuk terdeteksi di webhook (tipe & MIME), tapi konten belum bisa diunduh via API

---

## Prasyarat

- [Go](https://golang.org/dl/) 1.22 atau lebih baru (hanya untuk build)
- Server Linux/macOS

---

## Instalasi

```bash
git clone https://github.com/ramdadev/relix.git
cd relix
go mod tidy
```

### Build binary

```bash
go build -o relix .
```

Binary `relix` siap digunakan tanpa Go terinstall di server tujuan.

---

## Konfigurasi

Relix bisa dikonfigurasi lewat **flag CLI**, **environment variable**, atau file **`relix.yaml`** di direktori yang sama.

### Flag CLI

| Flag | Default | Keterangan |
|------|---------|-----------|
| `--host` | `0.0.0.0` | Host yang digunakan server |
| `--port` | `8080` | Port server |
| `--db` | `relix.db` | Path file SQLite untuk sesi WhatsApp |
| `--api-key` | _(kosong)_ | API key untuk autentikasi; kosongkan untuk nonaktifkan |
| `--webhook-url` | _(kosong)_ | URL tujuan POST untuk pesan masuk |
| `--rate-limit` | `10` | Maksimal request per detik (0 = nonaktif) |

### File `relix.yaml`

Salin dari contoh lalu sesuaikan:

```bash
cp relix.example.yaml relix.yaml
```

```yaml
host: 0.0.0.0
port: 8080
db: relix.db
api_key: ganti-dengan-kunci-rahasia
webhook_url: https://aplikasi-kamu.com/webhook/whatsapp
rate_limit: 10  # requests per second, 0 = nonaktif
```

---

## Menjalankan Server

```bash
# Tanpa auth
./relix serve

# Dengan API key dan webhook
./relix serve --api-key rahasia --webhook-url https://app.com/webhook

# Atau lewat konfigurasi file
./relix serve
```

---

## Autentikasi

Jika `--api-key` di-set, semua endpoint `/api/*` wajib menyertakan header:

```
X-API-Key: <api-key-kamu>
```

Endpoint `/health` tidak memerlukan autentikasi.

---

## API Reference

### Health Check

```
GET /health
```

Respon:
```json
{"status": "ok"}
```

---

### Daftar Semua Device

```
GET /api/devices
```

Respon:
```json
[
  {
    "id": "628123456789",
    "phone": "628123456789",
    "connected": true,
    "logged_in": true,
    "qr_pending": false,
    "webhook_url": "https://app.com/webhook/nomor-a"
  }
]
```

---

### Tambah Device Baru

```
POST /api/devices
Content-Type: application/json

{
  "webhook_url": "https://app.com/webhook/nomor-a"
}
```

Memulai proses QR scan untuk menghubungkan nomor WhatsApp baru. Body bersifat **opsional** — jika `webhook_url` dikosongkan, digunakan webhook global dari konfigurasi.

Respon (`201 Created`):
```json
{"device_id": "550e8400-e29b-41d4-a716-446655440000"}
```

> `device_id` ini bersifat sementara (UUID). Setelah QR berhasil discan, ID berubah menjadi nomor HP.

---

### QR Code Device

```
GET /api/devices/{id}/qr
```

Mengembalikan gambar PNG QR code yang bisa langsung dibuka di browser atau digunakan di aplikasi.

| Kondisi | HTTP Status |
|---------|-------------|
| QR tersedia | `200 OK` + gambar PNG |
| Sudah login | `409 Conflict` |
| QR belum siap | `503 Service Unavailable` — coba lagi sebentar |
| Device tidak ditemukan | `404 Not Found` |

---

### Status Device

```
GET /api/devices/{id}/status
```

Respon:
```json
{
  "id": "628123456789",
  "phone": "628123456789",
  "connected": true,
  "logged_in": true,
  "qr_pending": false
}
```

---

### Hapus Device

```
DELETE /api/devices/{id}
```

Logout dari WhatsApp dan hapus sesi device.

Respon: `204 No Content`

---

### Kirim Pesan Teks

```
POST /api/devices/{id}/send
Content-Type: application/json

{
  "phone": "628987654321",
  "message": "Halo dari Relix!"
}
```

Untuk **membalas (reply)** pesan tertentu, tambahkan `quoted_id` dan `quoted_sender`. Nilai keduanya tersedia di payload webhook incoming.

```json
{
  "phone": "628987654321",
  "message": "Balas nih!",
  "quoted_id": "ABCD1234EFGH5678",
  "quoted_sender": "628987654321"
}
```

Respon:
```json
{"status": "sent"}
```

---

### Mark as Read

```
POST /api/devices/{id}/message/read
Content-Type: application/json

{
  "phone": "628987654321",
  "message_id": "ABCD1234EFGH5678",
  "sender": "628987654321"
}
```

- `phone` — nomor chat (atau JID grup)
- `message_id` — dari field `message_id` di webhook incoming
- `sender` — siapa yang mengirim pesan; untuk chat pribadi sama dengan `phone`, untuk grup isi nomor pengirimnya

Respon:
```json
{"status": "ok"}
```

---

### Cek Nomor di WhatsApp

```
POST /api/devices/{id}/user/check
Content-Type: application/json

{
  "phones": ["628111222333", "628444555666"]
}
```

Respon:
```json
[
  {"phone": "628111222333", "is_on_whatsapp": true,  "jid": "628111222333@s.whatsapp.net"},
  {"phone": "628444555666", "is_on_whatsapp": false, "jid": ""}
]
```

---

### Kirim Media

Endpoint ini mendukung dua cara pengiriman media — via URL atau upload file langsung.

#### Via URL

```
POST /api/devices/{id}/send/media
Content-Type: application/json

{
  "phone": "628987654321",
  "url": "https://contoh.com/gambar.jpg",
  "caption": "Foto dari Relix"
}
```

#### Upload File Langsung

```
POST /api/devices/{id}/send/media
Content-Type: multipart/form-data

phone=628987654321
caption=Foto dari Relix
file=<binary>
```

```bash
curl -X POST http://localhost:8080/api/devices/628123456789/send/media \
  -H "X-API-Key: rahasia" \
  -F "phone=628987654321" \
  -F "caption=Foto dari Relix" \
  -F "file=@/path/ke/foto.jpg"
```

- MIME type `image/*` → dikirim sebagai **gambar**
- MIME type `audio/*` → dikirim sebagai **audio**
- Selain itu → dikirim sebagai **dokumen**
- Ukuran file maksimal: **32 MB**

Respon:
```json
{"status": "sent"}
```

---

## Webhook Pesan Masuk

Jika `webhook_url` dikonfigurasi, setiap pesan teks masuk (bukan dari diri sendiri) akan dikirim sebagai HTTP POST ke URL tersebut.

### Retry Otomatis

Jika pengiriman webhook gagal (network error atau server membalas HTTP 5xx), Relix akan otomatis mencoba ulang sebanyak **3 kali** dengan jeda eksponensial:

| Percobaan | Jeda sebelum retry |
|-----------|-------------------|
| 1 (awal) | — |
| 2 | 1 detik |
| 3 | 2 detik |
| 4 | 4 detik |

Error HTTP 4xx tidak di-retry karena dianggap kesalahan payload (retry tidak akan mengubah hasilnya).

### Format Payload

```json
{
  "event": "message",
  "message_id": "ABCD1234EFGH5678",
  "device_id": "628123456789",
  "from": "628111222333",
  "push_name": "Budi",
  "message": "Halo!",
  "media_type": "image",
  "media_mime": "image/jpeg",
  "caption": "foto ini",
  "is_group": false,
  "time": "2026-12-27T13:00:00Z"
}
```

| Field | Keterangan |
|-------|-----------|
| `message_id` | ID pesan — gunakan untuk reply (`quoted_id`) dan mark as read |
| `device_id` | Nomor WhatsApp yang menerima pesan |
| `from` | Nomor pengirim — gunakan sebagai `quoted_sender` saat reply |
| `push_name` | Nama tampilan pengirim |
| `message` | Isi teks (kosong jika pesan media) |
| `media_type` | `image`, `audio`, `video`, atau `document` (kosong jika pesan teks) |
| `media_mime` | MIME type media |
| `caption` | Caption media jika ada |
| `is_group` | `true` jika pesan dari grup |

---

## Activity Diagram

### 1. Menghubungkan Device Baru (QR Scan)

```mermaid
flowchart TD
    A([Mulai]) --> B[POST /api/devices]
    B --> C[Server buat device baru\ndan mulai QR session]
    C --> D[Terima device_id UUID]
    D --> E[Buka GET /api/devices/uuid/qr\ndi browser]
    E --> F{QR tersedia?}
    F -- Belum siap 503 --> E
    F -- Tersedia --> G[Tampilkan QR PNG]
    G --> H[Scan QR dengan\nWhatsApp di HP]
    H --> I{Berhasil?}
    I -- Gagal/Timeout --> J([Ulangi dari awal])
    I -- Berhasil --> K[Device terhubung\nID berubah jadi nomor HP]
    K --> L[GET /api/devices\nuntuk lihat nomor HP]
    L --> M([Selesai])
```

---

### 2. Mengirim Pesan Teks

```mermaid
flowchart TD
    A([Mulai]) --> B[POST /api/devices/id/send\ndengan phone dan message]
    B --> C{Device ditemukan?}
    C -- Tidak --> D[404 Not Found]
    C -- Ya --> E{Device terhubung?}
    E -- Tidak --> F[Error: not connected]
    E -- Ya --> G[Kirim pesan via whatsmeow]
    G --> H{Berhasil?}
    H -- Gagal --> I[500 Internal Server Error]
    H -- Berhasil --> J[200 OK\nstatus: sent]
    J --> K([Selesai])
```

---

### 3. Menerima Pesan Masuk (Webhook + Retry)

```mermaid
flowchart TD
    A([Pesan masuk dari WhatsApp]) --> B{Dari diri sendiri?}
    B -- Ya --> C([Abaikan])
    B -- Tidak --> D{Teks atau media\nyang dikenali?}
    D -- Tidak --> C
    D -- Ya --> E{webhook_url dikonfigurasi?}
    E -- Tidak --> C
    E -- Ya --> F[Susun payload:\nmessage_id, from, media_type, dll]
    F --> G[Kirim HTTP POST\nke webhook_url]
    G --> H{Respon?}
    H -- 2xx / 3xx / 4xx --> I([Selesai])
    H -- 5xx atau error --> J{Sudah 3x retry?}
    J -- Belum --> K[Tunggu 1s / 2s / 4s]
    K --> G
    J -- Ya --> L[Log error\nberhenti]
    L --> I
```

---

### 4. Mengirim Media

```mermaid
flowchart TD
    A([Mulai]) --> B{Content-Type?}
    B -- application/json --> C[Baca phone + url + caption]
    B -- multipart/form-data --> D[Baca phone + caption + file binary]
    C --> E[Download file dari URL]
    E --> F{Download berhasil?}
    F -- Gagal --> G[500 Error]
    F -- Berhasil --> H[Deteksi MIME type]
    D --> H
    H --> I{MIME type?}
    I -- image/* --> J[Upload sebagai\nMediaImage]
    I -- audio/* --> K[Upload sebagai\nMediaAudio]
    I -- lainnya --> L[Upload sebagai\nMediaDocument]
    J --> M[Kirim ImageMessage]
    K --> N[Kirim AudioMessage]
    L --> O[Kirim DocumentMessage]
    M & N & O --> P[200 OK\nstatus: sent]
    P --> Q([Selesai])
```

---

### 5. Restart Server (Reconnect Otomatis)

```mermaid
flowchart TD
    A([Server start]) --> B[Baca semua device\ndari SQLite]
    B --> C{Ada device\ntersimpan?}
    C -- Tidak --> D[Server siap\ntanpa device aktif]
    C -- Ya --> E[Loop tiap device]
    E --> F[Buat whatsmeow client\ndan connect]
    F --> G{Connect berhasil?}
    G -- Gagal --> H[Log warning\nlanjut device berikutnya]
    G -- Berhasil --> I[Device aktif]
    H --> E
    I --> E
    E --> J[Semua device diproses]
    J --> K[Server listening]
    K --> D
```

---

## Contoh Penggunaan Lengkap

```bash
# 1. Jalankan server
./relix serve --api-key rahasia --webhook-url https://app.com/webhook --rate-limit 10

# 2. Tambah device baru (opsional: webhook per-device)
curl -X POST http://localhost:8080/api/devices \
  -H "X-API-Key: rahasia" \
  -H "Content-Type: application/json" \
  -d '{"webhook_url": "https://app.com/webhook/nomor-a"}'
# → {"device_id": "uuid-xxx"}

# 3. Scan QR (buka di browser)
# http://localhost:8080/api/devices/uuid-xxx/qr

# 4. Cek list device (setelah scan berhasil)
curl http://localhost:8080/api/devices \
  -H "X-API-Key: rahasia"
# → [{"id": "628123...", "phone": "628123...", "connected": true, ...}]

# 5. Kirim pesan teks
curl -X POST http://localhost:8080/api/devices/628123456789/send \
  -H "X-API-Key: rahasia" \
  -H "Content-Type: application/json" \
  -d '{"phone": "628987654321", "message": "Halo dari Relix!"}'

# 6a. Kirim gambar via URL
curl -X POST http://localhost:8080/api/devices/628123456789/send/media \
  -H "X-API-Key: rahasia" \
  -H "Content-Type: application/json" \
  -d '{"phone": "628987654321", "url": "https://contoh.com/foto.jpg", "caption": "Ini foto"}'

# 6b. Kirim gambar via upload langsung
curl -X POST http://localhost:8080/api/devices/628123456789/send/media \
  -H "X-API-Key: rahasia" \
  -F "phone=628987654321" \
  -F "caption=Ini foto" \
  -F "file=@/path/ke/foto.jpg"

# 7. Reply (balas) pesan tertentu
# message_id dan from tersedia di payload webhook incoming
curl -X POST http://localhost:8080/api/devices/628123456789/send \
  -H "X-API-Key: rahasia" \
  -H "Content-Type: application/json" \
  -d '{
    "phone": "628987654321",
    "message": "Oke, sip!",
    "quoted_id": "ABCD1234EFGH5678",
    "quoted_sender": "628987654321"
  }'

# 8. Tandai pesan sebagai sudah dibaca
curl -X POST http://localhost:8080/api/devices/628123456789/message/read \
  -H "X-API-Key: rahasia" \
  -H "Content-Type: application/json" \
  -d '{
    "phone": "628987654321",
    "message_id": "ABCD1234EFGH5678",
    "sender": "628987654321"
  }'

# 9. Cek apakah nomor terdaftar di WhatsApp
curl -X POST http://localhost:8080/api/devices/628123456789/user/check \
  -H "X-API-Key: rahasia" \
  -H "Content-Type: application/json" \
  -d '{"phones": ["628987654321", "628111222333"]}'
# → [{"phone": "628987654321", "is_on_whatsapp": true, "jid": "628987654321@s.whatsapp.net"}, ...]

# 10. Hapus device
curl -X DELETE http://localhost:8080/api/devices/628123456789 \
  -H "X-API-Key: rahasia"
```

---

## Lisensi

MIT
