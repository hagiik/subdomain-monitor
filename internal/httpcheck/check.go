package httpcheck

import (
	"context"
	"crypto/tls"
	"net/http"
	"time"
)

type Result struct {
	Status    int
	LatencyMS int64
	TLSNotAfter *time.Time
}

func Check(ctx context.Context, host string, timeoutSec int) (*Result, error) {
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{ ServerName: host, MinVersion: tls.VersionTLS12 },
	}
	c := &http.Client{ Transport: tr, Timeout: time.Duration(timeoutSec)*time.Second }
	url := "https://" + host
	if ctx.Err() != nil { return nil, ctx.Err() }
	start := time.Now()
	resp, err := c.Get(url)
	if err != nil {
		// fallback http
		c = &http.Client{ Timeout: time.Duration(timeoutSec)*time.Second }
		start = time.Now()
		resp, err = c.Get("http://" + host)
		if err != nil { return nil, err }
	}
	defer resp.Body.Close()

	var notAfter *time.Time
	if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
		na := resp.TLS.PeerCertificates[0].NotAfter
		notAfter = &na
	}
	return &Result{
		Status: resp.StatusCode,
		LatencyMS: time.Since(start).Milliseconds(),
		TLSNotAfter: notAfter,
	}, nil
}
