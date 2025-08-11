package discovery

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

func FetchCT(ctx context.Context, domain string) ([]string, error) {
	q := url.QueryEscape("%." + domain)
	u := "https://crt.sh/?q=" + q + "&output=json"
	req, _ := http.NewRequestWithContext(ctx, "GET", u, nil)
	req.Header.Set("User-Agent", "domain-monitor/1.0")
	resp, err := http.DefaultClient.Do(req)
	if err != nil { return nil, err }
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil { return nil, err }

	var data []map[string]any
	decErr := json.Unmarshal(b, &data)
	if decErr != nil {
		// crt.sh kadang output per-baris
		lines := strings.Split(string(b), "\n")
		for _, ln := range lines {
			ln = strings.TrimSpace(ln)
			if ln == "" { continue }
			var m map[string]any
			if err := json.Unmarshal([]byte(ln), &m); err == nil {
				data = append(data, m)
			}
		}
	}

	set := map[string]struct{}{}
	for _, item := range data {
		name, _ := item["name_value"].(string)
		for _, h := range strings.Split(name, "\n") {
			h = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(h), "."))
			if h == "" { continue }
			if (h == domain) || strings.HasSuffix(h, "."+domain) {
				set[h] = struct{}{}
			}
		}
	}
	out := make([]string, 0, len(set))
	for k := range set { out = append(out, k) }
	sort.Strings(out)
	return out, nil
}
