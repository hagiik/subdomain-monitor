# Domain Monitor (Bahasa Indonesia)

<p align="right">
  English: <a href="./README.md">README.md</a>
</p>

Aplikasi Go + Docker untuk **menemukan & memantau subdomain** dari sebuah domain.
Kandidat diambil dari Certificate Transparency (CT) + **wordlist** opsional, lalu di‐resolve DNS & disimpan IP-nya, dilakukan HTTP check ringan (status, latency, masa berlaku TLS), dan ditampilkan di **dashboard**.
Semua **pengaturan bisa diubah dari UI** .

---

## Screenshot

![Domain Monitor – Dashboard](docs/assets/ui-dashboard.png)

---

## Fitur

* 🔎 Enumerasi subdomain (CT + wordlist opsional)
* 🤖 **Auto-IP filtering**: “Filter berdasarkan IP apex (otomatis)” hanya menampilkan host yang resolve ke IP apex/`www` (terdeteksi otomatis)
* 🧭 UI menampilkan **IP di bawah setiap kartu subdomain**
* 🧠 Pengaturan runtime (domain, filter, cron, extra hosts, wordlist) disimpan di Postgres
* ⏱️ Scheduler + tombol **Scan Now**
* 💾 Penyimpanan: `hosts`, `resolutions`, `http_checks`, `events`, `settings`

---

## Struktur Proyek

```
domain-monitor/
├─ cmd/
│  └─ api/
│     ├─ main.go
│     └─ templates/
│        ├─ layout.gohtml
│        └─ index.gohtml 
├─ internal/
│  ├─ config/
│  ├─ discovery/
│  ├─ dns/
│  ├─ httpcheck/
│  ├─ scheduler/
│  └─ store/postgres.go
├─ wordlists/
│  └─ small.txt            
├─ docs/
│  └─ assets/
│     └─ ui-dashboard.png  
├─ Dockerfile
├─ docker-compose.yml
└─ .env
```

> Folder `templates/` **wajib** berada di dalam **`cmd/api/`** karena file di-embed dengan `//go:embed`.

---

## Environment (.env)

```env
APP_PORT=8080
SCAN_CRON=@every 1h

# target awal (bisa diganti dari UI)
TARGET_DOMAIN=domainkamu.com

# Mode Auto-IP: resolve apex+www otomatis lalu dipakai untuk filter
AUTO_IP=true
FILTER_BY_IP=true
# biarkan kosong; dipakai hanya jika AUTO_IP=false
TARGET_IPS=

# opsional
EXTRA_HOSTS=
WORDLIST_FILE=/wordlists/small.txt

# Postgres
POSTGRES_USER=monitor
POSTGRES_PASSWORD=monitorpass
POSTGRES_DB=monitor
POSTGRES_HOST=db
POSTGRES_PORT=5432
DATABASE_URL=postgres://monitor:monitorpass@db:5432/monitor?sslmode=disable
```

### Catatan docker-compose

Mount folder `wordlists/` agar bisa ganti file tanpa rebuild:

```yaml
services:
  app:
    # ...
    volumes:
      - ./wordlists:/wordlists:ro
```

---

## Build & Jalankan

```bash
docker compose build --no-cache
docker compose up -d
```

Buka **[http://localhost:8080/](http://localhost:8080/)**

---

## Menggunakan UI

* **Target Domain** — domain yang ingin dipindai (mis. `example.com`)
* **Scan Cron** — jadwal pemindaian (`@every 30m` atau cron `0 * * * *`)
* **Filter berdasarkan IP apex (otomatis)** — jika ON, hanya tampilkan subdomain yang resolve ke IP apex/`www` (IP diambil otomatis setiap scan)
* **Auto-detected IPs** — daftar IP yang sedang dipakai filter (read-only)
* **Extra Hosts** — host yang **wajib** dipindai meski tidak muncul di CT (pisahkan dengan koma)
* **Wordlist file** — path di dalam container (mis. `/wordlists/small.txt`)

Klik **Save** untuk menyimpan (langsung berlaku).
Klik **Scan Now** untuk memindai segera.

### Apa itu “Filter berdasarkan IP apex (otomatis)”?

Fitur ini membatasi hasil hanya pada subdomain yang resolve ke IP yang sama dengan **apex** (`example.com`) dan `www.example.com`. Aplikasi akan me-resolve IP apex/`www` secara otomatis saat scan.
Matikan fitur ini untuk melihat **semua** subdomain terlepas dari IP/provider/CDN-nya.

---

## Wordlist (small.txt)

**`wordlists/small.txt`** adalah daftar prefix ringkas terkurasi untuk **melengkapi** hasil dari CT (terutama host yang tidak punya sertifikat sendiri).
Format: satu prefix per baris (mis. `api`, `dev`, `cdn`), huruf kecil, **tanpa titik**.

Cara pakai:

1. Pastikan `wordlists/small.txt` tersedia (sudah disertakan).
2. Di UI, set **Wordlist file** → `/wordlists/small.txt`.
3. **Save** → **Scan Now**.

Ingin cakupan lebih luas? Buat list yang lebih besar (mis. `/wordlists/big.txt`) dan arahkan UI ke file tersebut. Waktu scan akan lebih lama namun hasil lebih banyak.

---

## Cek IP Domain Secara Manual (opsional)

Berguna untuk memverifikasi DNS dari luar aplikasi atau memahami IP yang digunakan apex.

### Windows

```powershell
nslookup example.com
Resolve-DnsName example.com -Type A
Resolve-DnsName example.com -Type AAAA
```

### Mac / Linux

```bash
dig +short A example.com
dig +short AAAA example.com
dig +short A example.com @1.1.1.1
```

> Banyak domain resolve ke **lebih dari satu IP** (load balancing/CDN). Hasil bisa berbeda antar resolver.

---

## Troubleshooting

**UI tidak muncul / container restart loop**

* Pastikan template berada di `cmd/api/templates`.
* Di `main.go` terdapat:

  * `//go:embed templates/*.gohtml`
  * Render `"base"`: `c.HTML(http.StatusOK, "base", data)`
* Rebuild tanpa cache:
  `docker compose build --no-cache && docker compose up -d`

**Hasil sedikit**

* Matikan **Filter berdasarkan IP apex (otomatis)** agar semua IP/CDN terlihat.
* Gunakan **wordlist** yang lebih besar dan/atau isi **Extra Hosts** (seed umum).
* Klik **Scan Now** lalu lihat log: `docker logs -f dm-app`.

**Port tidak bisa diakses**

* `docker compose ps` harus menampilkan `0.0.0.0:8080->8080/tcp`.
* Periksa firewall OS untuk port 8080.

---

## (Opsional) API untuk Otomasi

* `POST /scan` — jalankan scan sekarang
  Body opsional: `{"domain":"example.com"}`

**Windows (PowerShell):**

```powershell
Invoke-RestMethod -Method POST -Uri http://localhost:8080/scan -ContentType 'application/json' -Body '{}'
```

**Mac/Linux (curl):**

```bash
curl -X POST http://localhost:8080/scan -H "Content-Type: application/json" -d '{}'
```

---

## Etika

Gunakan hanya untuk domain/IP milik sendiri atau yang kamu diberi izin untuk memantau. Patuhi hukum serta ketentuan layanan yang berlaku.

---

## Lisensi

MIT (atau lisensi pilihanmu).
