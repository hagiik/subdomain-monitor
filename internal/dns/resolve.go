package dns

import (
	"context"
	"net"
	"time"
)

func ResolveA(ctx context.Context, host string) ([]string, error) {
	d := &net.Resolver{}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	ips, err := d.LookupIPAddr(ctx, host)
	if err != nil { return nil, err }
	out := make([]string, 0, len(ips))
	for _, ip := range ips {
		out = append(out, ip.IP.String())
	}
	return out, nil
}
