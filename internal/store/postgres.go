package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	Pool *pgxpool.Pool
}

func New(ctx context.Context, dsn string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	s := &Store{Pool: pool}
	if err := s.initSchema(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() { s.Pool.Close() }

func (s *Store) initSchema(ctx context.Context) error {
	sql := `
CREATE TABLE IF NOT EXISTS hosts (
  id BIGSERIAL PRIMARY KEY,
  fqdn TEXT UNIQUE NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS resolutions (
  host_id BIGINT REFERENCES hosts(id) ON DELETE CASCADE,
  ip INET NOT NULL,
  first_seen TIMESTAMPTZ NOT NULL,
  last_seen  TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (host_id, ip)
);
CREATE INDEX IF NOT EXISTS idx_resolutions_ip ON resolutions (ip);

CREATE TABLE IF NOT EXISTS http_checks (
  host_id BIGINT REFERENCES hosts(id) ON DELETE CASCADE,
  status_code INT,
  latency_ms BIGINT,
  tls_not_after TIMESTAMPTZ,
  checked_at TIMESTAMPTZ NOT NULL,
  PRIMARY KEY (host_id, checked_at)
);

CREATE TABLE IF NOT EXISTS events (
  id BIGSERIAL PRIMARY KEY,
  type TEXT NOT NULL,
  host_id BIGINT REFERENCES hosts(id) ON DELETE SET NULL,
  payload JSONB NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- runtime settings for UI
CREATE TABLE IF NOT EXISTS settings (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL
);
`
	_, err := s.Pool.Exec(ctx, sql)
	return err
}

func (s *Store) UpsertHost(ctx context.Context, fqdn string) (int64, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `
INSERT INTO hosts (fqdn) VALUES ($1)
ON CONFLICT (fqdn) DO UPDATE SET fqdn = EXCLUDED.fqdn
RETURNING id
`, fqdn).Scan(&id)
	return id, err
}

func (s *Store) UpsertResolution(ctx context.Context, hostID int64, ip string, t time.Time) error {
	_, err := s.Pool.Exec(ctx, `
INSERT INTO resolutions (host_id, ip, first_seen, last_seen)
VALUES ($1, $2, $3, $3)
ON CONFLICT (host_id, ip) DO UPDATE SET last_seen = EXCLUDED.last_seen
`, hostID, ip, t)
	return err
}

func (s *Store) InsertHTTPCheck(ctx context.Context, hostID int64, status int, latency int64, tlsNA *time.Time, t time.Time) error {
	_, err := s.Pool.Exec(ctx, `
INSERT INTO http_checks (host_id, status_code, latency_ms, tls_not_after, checked_at)
VALUES ($1, $2, $3, $4, $5)
`, hostID, status, latency, tlsNA, t)
	return err
}

func (s *Store) InsertEvent(ctx context.Context, typ string, hostID *int64, payload []byte) error {
	_, err := s.Pool.Exec(ctx, `
INSERT INTO events (type, host_id, payload) VALUES ($1, $2, $3)
`, typ, hostID, payload)
	return err
}

func (s *Store) ListHostsByDomain(ctx context.Context, domain string) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `
SELECT fqdn
FROM hosts
WHERE fqdn = $1 OR fqdn LIKE '%.' || $1
ORDER BY fqdn ASC
`, domain)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var fq string
		if err := rows.Scan(&fq); err != nil {
			return nil, err
		}
		out = append(out, fq)
	}
	return out, rows.Err()
}

func (s *Store) ListHostsByIP(ctx context.Context, ip string) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `
SELECT DISTINCT h.fqdn
FROM hosts h
JOIN resolutions r ON r.host_id = h.id
WHERE r.ip = $1::inet
ORDER BY h.fqdn ASC
`, ip)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var fq string
		if err := rows.Scan(&fq); err != nil {
			return nil, err
		}
		out = append(out, fq)
	}
	return out, rows.Err()
}


type HostWithIPs struct {
	FQDN string
	IPs  []string
}

func (s *Store) ListHostsWithIPsByDomain(ctx context.Context, domain string) ([]HostWithIPs, error) {
	rows, err := s.Pool.Query(ctx, `
SELECT
  h.fqdn,
  COALESCE(ARRAY_AGG(DISTINCT r.ip::text ORDER BY r.ip::text) FILTER (WHERE r.ip IS NOT NULL), '{}') AS ips
FROM hosts h
LEFT JOIN resolutions r ON r.host_id = h.id
WHERE h.fqdn = $1 OR h.fqdn LIKE '%.' || $1
GROUP BY h.fqdn
ORDER BY h.fqdn ASC
`, domain)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []HostWithIPs
	for rows.Next() {
		var it HostWithIPs
		if err := rows.Scan(&it.FQDN, &it.IPs); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}


func (s *Store) GetSettingsMap(ctx context.Context) (map[string]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT key, value FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		m[k] = v
	}
	return m, rows.Err()
}

func (s *Store) UpsertSetting(ctx context.Context, key, value string) error {
	_, err := s.Pool.Exec(ctx, `
INSERT INTO settings (key, value) VALUES ($1, $2)
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value
`, key, value)
	return err
}

func (s *Store) WithTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
