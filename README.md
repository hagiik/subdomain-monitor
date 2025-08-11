# Domain Monitor

<p align="right">
  Bahasa Indonesia: <a href="./README.id.md">README.id.md</a>
</p>

A Go + Docker app to **discover and monitor subdomains** for a target domain.
It aggregates candidates from Certificate Transparency (CT) plus an optional **wordlist**, resolves DNS and stores IPs, runs lightweight HTTP checks (status, latency, TLS expiry), and renders a **Tailwind**.
All **settings can be changed in the UI**.

## Screenshot

![Domain Monitor – Dashboard](docs/assets/ui-dashboard.png)

## Features

* 🔎 Subdomain discovery (CT + optional wordlist)
* 🤖 **Auto-IP filtering**: “Filter by apex IP (auto)” shows only hosts resolving to the apex/`www` IPs (detected automatically)
* 🧭 UI shows **IPs under each subdomain card**
* 🧠 Runtime settings (domain, filter, cron, extra hosts, wordlist) persisted in Postgres
* ⏱️ Scheduler + **Scan Now**
* 💾 Storage: `hosts`, `resolutions`, `http_checks`, `events`, `settings`

---

## Project structure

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

> `templates/` must live **inside `cmd/api/`** because files are embedded with `//go:embed`.

---

## Environment (.env)

```env
APP_PORT=8080
SCAN_CRON=@every 1h

# main target (change anytime from UI)
TARGET_DOMAIN=triintimandiri.com

# Auto-IP mode: resolve apex+www automatically and use those IPs for filtering
AUTO_IP=true
FILTER_BY_IP=true
# leave empty; used only if AUTO_IP=false
TARGET_IPS=

# optional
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

### docker-compose note

Mount `wordlists/` so you can switch lists without rebuilding:

```yaml
services:
  app:
    # ...
    volumes:
      - ./wordlists:/wordlists:ro
```

---

## Build & run

```bash
docker compose build --no-cache
docker compose up -d
```

Open **[http://localhost:8080/](http://localhost:8080/)**

---

## Using the UI

* **Target Domain** — domain to scan (e.g., `example.com`)
* **Scan Cron** — schedule (`@every 30m` or cron like `0 * * * *`)
* **Filter by apex IP (auto)** — when ON, only show subdomains that resolve to the apex/`www` IPs (detected automatically)
* **Auto-detected IPs** — read-only IP chips currently used by the filter
* **Extra Hosts** — hosts that must be scanned even if CT doesn’t list them (comma-separated)
* **Wordlist file** — path inside container (e.g., `/wordlists/small.txt`)

Click **Save** to persist (applies immediately).
Click **Scan Now** to run a scan immediately.

### What is “Filter by apex IP (auto)”?

It restricts results to subdomains that resolve to the same IPs as the apex (`example.com`) and `www.example.com`, which the app resolves automatically on each scan.
Turn it **OFF** to see **all** subdomains regardless of IP/provider/CDN.

---

## Wordlist (small.txt)

**`wordlists/small.txt`** is a compact, curated prefix list to **boost discovery** beyond CT (especially hosts without their own certificates).
Format: one prefix per line (e.g., `api`, `dev`, `cdn`), lowercase, **no dots**.

How to use:

1. Keep `wordlists/small.txt` (already included).
2. In the UI, set **Wordlist file** → `/wordlists/small.txt`.
3. **Save** → **Scan Now**.

Want broader coverage? Create a larger list (e.g., `/wordlists/big.txt`) and point the UI to it. Scans will take longer but find more.

---

## Manually checking the domain’s IP (optional)

Useful when toggling the filter or verifying DNS externally.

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

> Many domains resolve to multiple IPs (load balancing/CDN). Results may vary across resolvers.

---

## Troubleshooting

**UI doesn’t load / container restarts**

* Ensure templates are in `cmd/api/templates`.
* In `main.go` you have:

  * `//go:embed templates/*.gohtml`
  * Rendering `"base"`: `c.HTML(http.StatusOK, "base", data)`
* Rebuild without cache:
  `docker compose build --no-cache && docker compose up -d`

**Few hosts found**

* Turn **Filter by apex IP (auto)** **OFF** to see all IPs/CDNs.
* Use a larger **wordlist** and/or seed **Extra Hosts**.
* Click **Scan Now** then check logs: `docker logs -f dm-app`.

**Port not reachable**

* `docker compose ps` should show `0.0.0.0:8080->8080/tcp`.
* Check OS firewall for port 8080.

---

## (Optional) Automation API

* `POST /scan` — trigger a scan now
  Optional body: `{"domain":"example.com"}`

**Windows (PowerShell):**

```powershell
Invoke-RestMethod -Method POST -Uri http://localhost:8080/scan -ContentType 'application/json' -Body '{}'
```

**Mac/Linux (curl):**

```bash
curl -X POST http://localhost:8080/scan -H "Content-Type: application/json" -d '{}'
```

---

## Ethics

Use this tool only for domains/IPs you own or are authorized to monitor. Respect local laws and provider ToS.

---

## License

MIT (or your preferred license).
