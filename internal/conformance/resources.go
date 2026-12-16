package conformance

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
)

// maxResourceBytes bounds one resource read: a subtitle file or a font bundle is small, and a runaway body must not hold the run.
const maxResourceBytes = 16 << 20

// resourceRef is one subtitle or font URL a plan names.
type resourceRef struct {
	kind string // subtitle or font
	url  string
}

// planResources lists the subtitle and font URLs a plan names, each once: the url and font_bundle_url of every inventory entry and the url of
// the selected subtitle's artifact. A field the plan leaves out names nothing.
func planResources(plan json.RawMessage) ([]resourceRef, error) {
	var p struct {
		Subtitle struct {
			Inventory []struct {
				URL           string `json:"url"`
				FontBundleURL string `json:"font_bundle_url"`
			} `json:"inventory"`
			Artifact struct {
				URL string `json:"url"`
			} `json:"artifact"`
		} `json:"subtitle"`
	}
	if err := json.Unmarshal(plan, &p); err != nil {
		return nil, errors.New("the plan is not the expected JSON")
	}
	var out []resourceRef
	seen := map[string]bool{}
	add := func(kind, raw string) {
		if raw != "" && !seen[raw] {
			seen[raw] = true
			out = append(out, resourceRef{kind, raw})
		}
	}
	for _, item := range p.Subtitle.Inventory {
		add("subtitle", item.URL)
		add("font", item.FontBundleURL)
	}
	add("subtitle", p.Subtitle.Artifact.URL)
	return out, nil
}

// resources reads each subtitle and font URL of the open plan once, through the executor the plan runs on, and records the kind, the path, the
// status and the bytes of each. A read that fails or answers an error status is a record, not a failed run: the cell judges it.
func (r *playRun) resources(ctx context.Context) error {
	r.mu.Lock()
	cur := r.cur
	r.mu.Unlock()
	if cur.opened == nil {
		return errors.New("resources: no plan is open")
	}
	refs, err := planResources(cur.opened)
	if err != nil {
		return err
	}
	direct := cur.executor == "gateway"
	client, transport := r.api.http, "regular"
	switch {
	case direct:
		client, transport = r.api.loopback, "direct"
	case cur.http11:
		client = r.api.h1
	}
	for _, ref := range refs {
		status, n := r.readResource(ctx, client, cur, ref.url, direct)
		r.rec.resource(ref.kind, transport, status, n)
	}
	return nil
}

// readResource reads one resource and returns the status (0 when no response came) and the bytes it read.
func (r *playRun) readResource(ctx context.Context, client *http.Client, cur current, raw string, direct bool) (int, int64) {
	var u *url.URL
	var err error
	if direct {
		// A gateway plan's resource URLs are loopback URLs, as its media URL is; one left on the server's address was not rewritten.
		if u, err = url.Parse(raw); err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" {
			return 0, 0
		}
	} else if u, err = resolveMedia(r.c.Request.Origin, raw); err != nil {
		return 0, 0
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return 0, 0
	}
	req.Header = r.api.MediaHeaders(cur.info)
	res, err := client.Do(req)
	if err != nil {
		return 0, 0
	}
	defer res.Body.Close()
	n, _ := io.Copy(io.Discard, io.LimitReader(res.Body, maxResourceBytes))
	return res.StatusCode, n
}
