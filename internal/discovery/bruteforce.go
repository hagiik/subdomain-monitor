package discovery

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

func WordlistCandidates(ctx context.Context, domain, wlPath string) ([]string, error) {
	b, err := os.ReadFile(filepath.Clean(wlPath))
	if err != nil { return nil, err }
	lines := strings.Split(string(b), "\n")
	out := make([]string, 0, len(lines))
	for _, s := range lines {
		s = strings.TrimSpace(s)
		if s == "" || strings.HasPrefix(s, "#") { continue }
		out = append(out, strings.ToLower(s)+"."+domain)
	}
	return out, nil
}
