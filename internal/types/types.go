package types

import "time"

type Host struct {
	ID        int64     `db:"id" json:"id"`
	FQDN      string    `db:"fqdn" json:"fqdn"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}

type Resolution struct {
	HostID    int64     `db:"host_id" json:"host_id"`
	IP        string    `db:"ip" json:"ip"`
	FirstSeen time.Time `db:"first_seen" json:"first_seen"`
	LastSeen  time.Time `db:"last_seen" json:"last_seen"`
}

type HTTPCheck struct {
	HostID      int64     `db:"host_id" json:"host_id"`
	StatusCode  int       `db:"status_code" json:"status_code"`
	LatencyMS   int64     `db:"latency_ms" json:"latency_ms"`
	TLSNotAfter *time.Time `db:"tls_not_after" json:"tls_not_after,omitempty"`
	CheckedAt   time.Time `db:"checked_at" json:"checked_at"`
}

type Event struct {
	ID        int64     `db:"id" json:"id"`
	Type      string    `db:"type" json:"type"`
	HostID    *int64    `db:"host_id" json:"host_id,omitempty"`
	Payload   []byte    `db:"payload" json:"payload"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}