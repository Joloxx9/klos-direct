package plan

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/darthShadow/shunpike/device"
)

const (
	session = "11111111-1111-4111-8111-111111111111"
	token   = "0123456789abcdef0123456789abcdef"
	loop    = "http://127.0.0.1:41234/d/" + token
)

var extra = []string{"windowed", "position", "duration"}

// fakeCore records the routes Open stages and answers loopback URLs as the
// gateway does: the resource's path, then its query when the resource carries one.
type fakeCore struct {
	routes []device.Route
	failed [][2]string
	staged []*fakeStaged
	err    error
}

// fakeStaged is a staged route that records what the caller does with it.
type fakeStaged struct {
	ref       device.RouteRef
	urls      []string
	activated bool
	discarded bool
}

func (s *fakeStaged) Ref() device.RouteRef { return s.ref }
func (s *fakeStaged) URLs() []string       { return s.urls }
func (s *fakeStaged) Activate() error      { s.activated = true; return nil }
func (s *fakeStaged) Discard()             { s.discarded = true }

func (f *fakeCore) StageRoute(_ context.Context, r device.Route) (Staged, error) {
	f.routes = append(f.routes, r)
	if f.err != nil {
		return nil, f.err
	}
	st := &fakeStaged{ref: device.RouteRef{ID: r.ID, Serial: uint64(len(f.routes))}}
	if !r.Regular {
		st.urls = make([]string, len(r.Resources))
		for i, res := range r.Resources {
			st.urls[i] = loop + res.Path
			if res.RawQuery != "" {
				st.urls[i] += "?" + res.RawQuery
			}
		}
	}
	f.staged = append(f.staged, st)
	return st, nil
}

func (f *fakeCore) FailOpen(id, reason string) device.RouteRef {
	f.failed = append(f.failed, [2]string{id, reason})
	return device.RouteRef{ID: id, Serial: uint64(100 + len(f.failed))}
}

// openPlain opens a plan with no injected headers, as most tests do.
func openPlain(c Core, base *url.URL, raw []byte) (Opened, error) {
	return Open(context.Background(), c, base, raw, Headers{})
}

func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// planOf reads a recorded decision and returns its playback_plan as a Direct plan,
// after edit changes it.
func planOf(t *testing.T, fixture string, edit func(p map[string]any)) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "protocol_v3", fixture))
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		PlaybackPlan map[string]any `json:"playback_plan"`
	}
	if err := json.Unmarshal(raw, &d); err != nil || d.PlaybackPlan == nil {
		t.Fatalf("%s holds no playback_plan: %v", fixture, err)
	}
	d.PlaybackPlan["media_transport"] = "direct"
	if edit != nil {
		edit(d.PlaybackPlan)
	}
	b, err := json.Marshal(d.PlaybackPlan)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func stream(rest string) string { return "/api/v2/stream/" + session + rest }

func sub(file, query string) device.Resource {
	return device.Resource{Path: stream("/subtitles/" + file), RawQuery: query, Query: device.QueryIdentity, Extra: extra}
}

func font(n, query string) device.Resource {
	return device.Resource{Path: stream("/subtitles/" + n + "/fonts"), RawQuery: query, Query: device.QueryExact}
}

const externalKey = "file_id=42&external_subtitle_key=f903db1c5624c46c4a2c20f2fd8cd247fc0d46e6471c91d4ddb651ae4e039448"

func TestProgressiveFixturesBuildTheirResources(t *testing.T) {
	progressive := device.Resource{Path: stream(""), Query: device.QueryAny}
	cases := []struct {
		fixture string
		want    []device.Resource
	}{
		{"decision_response.json", []device.Resource{
			progressive,
			sub("0.vtt", externalKey),
			sub("1.ass", "file_id=42&embedded_stream_index=0"),
			font("1", "file_id=42&embedded_stream_index=0"),
			sub("2.sup", "file_id=42&embedded_stream_index=1"),
			sub("4.vtt", "file_id=42"),
		}},
		{"direct-decision_response.json", []device.Resource{
			progressive,
			sub("0.vtt", externalKey),
			sub("1.vtt", "file_id=42&embedded_stream_index=3"),
		}},
		{"native-decision_response.json", []device.Resource{
			progressive,
			sub("0.vtt", externalKey),
			sub("1.vtt", "file_id=42&embedded_stream_index=3"),
		}},
	}
	for _, c := range cases {
		fc := &fakeCore{}
		got, err := openPlain(fc, mustURL(t, "https://example.com"), planOf(t, c.fixture, nil))
		if err != nil {
			t.Errorf("%s: Open: %v", c.fixture, err)
			continue
		}
		if len(fc.routes) != 1 {
			t.Errorf("%s: %d routes opened, want 1", c.fixture, len(fc.routes))
			continue
		}
		if !reflect.DeepEqual(fc.routes[0].Resources, c.want) {
			t.Errorf("%s: the resources built are %+v, want %+v", c.fixture, fc.routes[0].Resources, c.want)
		}
		if got.Executor != ExecutorGateway {
			t.Errorf("%s: executor %q, want gateway", c.fixture, got.Executor)
		}
		var out struct {
			Stream struct {
				URL string `json:"url"`
			} `json:"stream"`
		}
		if err := json.Unmarshal(got.Plan, &out); err != nil || out.Stream.URL != loop+stream("") {
			t.Errorf("%s: stream.url is %q, want %q (%v)", c.fixture, out.Stream.URL, loop+stream(""), err)
		}
	}
}

func TestEverySubtitleAndFontURLIsRewrittenToItsLoopbackURL(t *testing.T) {
	fc := &fakeCore{}
	got, err := openPlain(fc, mustURL(t, "https://example.com"), planOf(t, "decision_response.json", nil))
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Subtitle struct {
			Inventory []struct {
				URL  string `json:"url"`
				Font string `json:"font_bundle_url"`
			} `json:"inventory"`
		} `json:"subtitle"`
	}
	if err := json.Unmarshal(got.Plan, &out); err != nil {
		t.Fatal(err)
	}
	want := map[int][2]string{
		0: {loop + stream("/subtitles/0.vtt") + "?" + externalKey, ""},
		1: {loop + stream("/subtitles/1.ass") + "?file_id=42&embedded_stream_index=0", loop + stream("/subtitles/1/fonts") + "?file_id=42&embedded_stream_index=0"},
		2: {loop + stream("/subtitles/2.sup") + "?file_id=42&embedded_stream_index=1", ""},
		3: {"", ""},
		4: {loop + stream("/subtitles/4.vtt") + "?file_id=42", ""},
	}
	if len(out.Subtitle.Inventory) != len(want) {
		t.Fatalf("%d inventory entries, want %d", len(out.Subtitle.Inventory), len(want))
	}
	for i, w := range want {
		item := out.Subtitle.Inventory[i]
		if item.URL != w[0] || item.Font != w[1] {
			t.Errorf("inventory %d: url %q font %q, want url %q font %q", i, item.URL, item.Font, w[0], w[1])
		}
	}
}

func TestTheSelectedSubtitleArtifactIsRewrittenToo(t *testing.T) {
	fc := &fakeCore{}
	artifact := "/stream/" + session + "/subtitles/1.vtt?file_id=42&embedded_stream_index=3"
	raw := planOf(t, "direct-decision_response.json", func(p map[string]any) {
		p["subtitle"].(map[string]any)["artifact"] = map[string]any{"url": artifact, "mime_type": "text/vtt", "format": "vtt", "timing_origin_seconds": 0}
	})
	got, err := openPlain(fc, mustURL(t, "https://example.com"), raw)
	if err != nil {
		t.Fatalf("a plan with a selected sidecar subtitle must open: %v", err)
	}
	var out struct {
		Subtitle struct {
			Artifact struct {
				URL string `json:"url"`
			} `json:"artifact"`
		} `json:"subtitle"`
	}
	if err := json.Unmarshal(got.Plan, &out); err != nil {
		t.Fatal(err)
	}
	want := loop + stream("/subtitles/1.vtt") + "?file_id=42&embedded_stream_index=3"
	if out.Subtitle.Artifact.URL != want {
		t.Errorf("artifact url is %q, want %q", out.Subtitle.Artifact.URL, want)
	}
}

func TestHLSPlansBuildTheMasterAndSegmentResources(t *testing.T) {
	hlsPath := "/api/v2/playback/transcode/" + session
	master := device.Resource{Path: hlsPath + "/master.m3u8", Query: device.QueryAny}
	segment := device.Resource{Path: hlsPath + "/segment", Child: true, Query: device.QueryAny}
	for _, fixture := range []string{"hls-subtitle-rendition-decision_response.json", "hls-subtitle-renditions-all-decision_response.json", "learned-limit-decision_response.json"} {
		fc := &fakeCore{}
		got, err := openPlain(fc, mustURL(t, "https://example.com"), planOf(t, fixture, nil))
		if err != nil {
			t.Errorf("%s: Open: %v", fixture, err)
			continue
		}
		var hls []device.Resource
		for _, r := range fc.routes[0].Resources {
			if strings.HasPrefix(r.Path, "/api/v2/playback/transcode/") {
				hls = append(hls, r)
			}
		}
		if !reflect.DeepEqual(hls, []device.Resource{master, segment}) {
			t.Errorf("%s: the HLS resources are %+v, want the master and the segment directory only", fixture, hls)
		}
		var out struct {
			Stream struct {
				URL string `json:"url"`
			} `json:"stream"`
		}
		if err := json.Unmarshal(got.Plan, &out); err != nil || out.Stream.URL != loop+master.Path {
			t.Errorf("%s: stream.url is %q, want %q (%v)", fixture, out.Stream.URL, loop+master.Path, err)
		}
	}
}

// matches reports whether resource r covers request path p, as device.Resource
// documents it: the exact path, or with Child one more path segment below it.
func matches(r device.Resource, p string) bool {
	if !r.Child {
		return p == r.Path
	}
	rest, ok := strings.CutPrefix(p, r.Path+"/")
	return ok && rest != "" && !strings.Contains(rest, "/")
}

func coveredBy(rs []device.Resource, p string) bool {
	for _, r := range rs {
		if matches(r, p) {
			return true
		}
	}
	return false
}

func TestSiblingSessionsAndTheConnectionReadMatchNoResource(t *testing.T) {
	const other = "22222222-2222-4222-8222-222222222222"
	fcP, fcH := &fakeCore{}, &fakeCore{}
	if _, err := openPlain(fcP, mustURL(t, "https://example.com"), planOf(t, "decision_response.json", nil)); err != nil {
		t.Fatal(err)
	}
	if _, err := openPlain(fcH, mustURL(t, "https://example.com"), planOf(t, "learned-limit-decision_response.json", nil)); err != nil {
		t.Fatal(err)
	}
	progressive, hls := fcP.routes[0].Resources, fcH.routes[0].Resources
	hlsPath := "/api/v2/playback/transcode/"
	for _, p := range []string{
		"/api/v2/stream/" + other,
		"/api/v2/stream/" + other + "/subtitles/0.vtt",
		"/api/v2/playback/connection",
		"/api/v2/playback/bandwidth-probe",
		"/api/v2/stream/" + session + "/subtitles",
		"/api/v2/stream/" + session + "/other",
	} {
		if coveredBy(progressive, p) || coveredBy(hls, p) {
			t.Errorf("%s is covered by a resource built for session %s", p, session)
		}
	}
	for _, p := range []string{
		hlsPath + other + "/master.m3u8",
		hlsPath + other + "/segment/seg-1.ts",
		hlsPath + session + "/segment/a/b",
		hlsPath + session + "/segment",
		hlsPath + session + "/segment/",
		"/api/v2/stream/" + session,
	} {
		if coveredBy(hls, p) {
			t.Errorf("%s is covered by a resource built for the HLS plan of session %s", p, session)
		}
	}
	if !coveredBy(hls, hlsPath+session+"/segment/seg-1.ts") || !coveredBy(hls, hlsPath+session+"/master.m3u8") || !coveredBy(progressive, "/api/v2/stream/"+session) {
		t.Error("a path the plan needs is not covered by its resources")
	}
}

func TestParallelRangeURLIsRemovedAndHeaderRefreshStays(t *testing.T) {
	fc := &fakeCore{}
	refresh := "/api/v2/playback/sessions/" + session + "/headers"
	raw := planOf(t, "decision_response.json", func(p map[string]any) {
		s := p["stream"].(map[string]any)
		s["parallel_range_url"] = "https://media.example.net/stream/" + session
		s["header_refresh_url"] = refresh
	})
	got, err := openPlain(fc, mustURL(t, "https://example.com"), raw)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Stream map[string]any `json:"stream"`
	}
	if err := json.Unmarshal(got.Plan, &out); err != nil {
		t.Fatal(err)
	}
	if _, present := out.Stream["parallel_range_url"]; present {
		t.Errorf("parallel_range_url is still in the plan: %v", out.Stream["parallel_range_url"])
	}
	if out.Stream["header_refresh_url"] != refresh {
		t.Errorf("header_refresh_url is %v, want it unchanged", out.Stream["header_refresh_url"])
	}
}

func TestUnknownMediaStringRejectsThePlan(t *testing.T) {
	cases := map[string]func(p map[string]any){
		"a v1 media URL in an unknown field": func(p map[string]any) { p["mirror_url"] = "/stream/" + session + "/other" },
		"a v2 transcode URL in a nested map": func(p map[string]any) {
			p["stream"].(map[string]any)["backup"] = map[string]any{"u": "/api/v2/playback/transcode/" + session + "/x"}
		},
		"an absolute media URL in a list": func(p map[string]any) { p["alternates"] = []any{"https://example.com/api/v2/stream/" + session} },
		"a second font URL the plan lists too": func(p map[string]any) {
			p["subtitle"].(map[string]any)["fonts"] = []any{"/stream/" + session + "/subtitles/9/fonts?file_id=42"}
		},
	}
	for name, edit := range cases {
		fc := &fakeCore{}
		_, err := openPlain(fc, mustURL(t, "https://example.com"), planOf(t, "decision_response.json", edit))
		if !errors.Is(err, device.ErrNotRunnable) {
			t.Errorf("%s: error %v, want plan_not_runnable", name, err)
		}
		if len(fc.routes) != 0 {
			t.Errorf("%s: a route was opened for a plan that must be rejected", name)
		}
		if len(fc.failed) != 1 || fc.failed[0][1] != "no_path" {
			t.Errorf("%s: failed opens = %v, want the open failed once", name, fc.failed)
		}
	}
}

func TestMediaOffTheBaseOriginOrOffTheMediaRoutesRejectsThePlan(t *testing.T) {
	cases := map[string]string{
		"another origin":               "https://cdn.example.net/api/v2/stream/" + session,
		"another scheme":               "http://example.com/api/v2/stream/" + session,
		"a network-path reference":     "//cdn.example.net/api/v2/stream/" + session,
		"a v1 route":                   "/api/v1/stream/" + session,
		"a route that is not media":    "/api/v2/playback/connection",
		"a dot segment":                "/api/v2/stream/" + session + "/../other",
		"an encoded slash":             "/api/v2/stream/" + session + "%2Fother",
		"a stream with a second level": "/api/v2/stream/" + session + "/extra",
		"a relative path":              "api/v2/stream/" + session,
		"an empty URL":                 "",
	}
	for name, u := range cases {
		fc := &fakeCore{}
		_, err := openPlain(fc, mustURL(t, "https://example.com"), planOf(t, "decision_response.json", func(p map[string]any) {
			p["stream"].(map[string]any)["url"] = u
		}))
		if !errors.Is(err, device.ErrNotRunnable) || len(fc.routes) != 0 {
			t.Errorf("%s: error %v with %d routes opened, want plan_not_runnable and none", name, err, len(fc.routes))
		}
	}
}

func TestBasePathIsStrippedOnce(t *testing.T) {
	base := mustURL(t, "https://example.com/silo")
	cases := []struct {
		name, streamURL string
		ok              bool
	}{
		{"a relative URL is already at the API root", "/api/v2/stream/" + session, true},
		{"an absolute URL under the base path", "https://example.com/silo/api/v2/stream/" + session, true},
		{"the base path twice", "https://example.com/silo/silo/api/v2/stream/" + session, false},
		{"an absolute URL outside the base path", "https://example.com/api/v2/stream/" + session, false},
	}
	for _, c := range cases {
		fc := &fakeCore{}
		_, err := openPlain(fc, base, planOf(t, "decision_response.json", func(p map[string]any) {
			p["stream"].(map[string]any)["url"] = c.streamURL
		}))
		switch {
		case c.ok && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.ok && fc.routes[0].Resources[0].Path != stream(""):
			t.Errorf("%s: path %q, want %q with the base path gone", c.name, fc.routes[0].Resources[0].Path, stream(""))
		case !c.ok && !errors.Is(err, device.ErrNotRunnable):
			t.Errorf("%s: error %v, want plan_not_runnable", c.name, err)
		}
	}
}

func TestQueryOnTheStreamURLTravelsOnTheLoopbackURL(t *testing.T) {
	fc := &fakeCore{}
	got, err := openPlain(fc, mustURL(t, "https://example.com"), planOf(t, "decision_response.json", func(p map[string]any) {
		p["stream"].(map[string]any)["url"] = "/stream/" + session + "?x=1"
	}))
	if err != nil {
		t.Fatal(err)
	}
	if r := fc.routes[0].Resources[0]; r.RawQuery != "" || r.Query != device.QueryAny {
		t.Errorf("the stream resource is %+v, want any query and none recorded", r)
	}
	var out struct {
		Stream struct {
			URL string `json:"url"`
		} `json:"stream"`
	}
	if err := json.Unmarshal(got.Plan, &out); err != nil {
		t.Fatal(err)
	}
	if want := loop + stream("") + "?x=1"; out.Stream.URL != want {
		t.Errorf("stream.url is %q, want %q", out.Stream.URL, want)
	}
}

// A signed st or token query would travel on the loopback URL and work off the device, so a
// Direct plan that holds one is refused wherever it sits, and the refusal names no value.
func TestSignedQueryRefusesADirectPlan(t *testing.T) {
	const secret = "SIGNEDVALUE"
	cases := map[string]func(p map[string]any){
		"st on the stream URL": func(p map[string]any) {
			p["stream"].(map[string]any)["url"] = "/stream/" + session + "?st=" + secret + "&x=1"
		},
		"token on the stream URL": func(p map[string]any) {
			p["stream"].(map[string]any)["url"] = "/stream/" + session + "?x=1&token=" + secret
		},
		"an encoded st key": func(p map[string]any) { p["stream"].(map[string]any)["url"] = "/stream/" + session + "?%73t=" + secret },
		"st on a subtitle track URL": func(p map[string]any) {
			inventory(p)[0].(map[string]any)["url"] = "/stream/" + session + "/subtitles/0.vtt?file_id=42&st=" + secret
		},
		"token on a font bundle URL": func(p map[string]any) {
			inventory(p)[1].(map[string]any)["font_bundle_url"] = "/stream/" + session + "/subtitles/1/fonts?file_id=42&embedded_stream_index=0&token=" + secret
		},
		"st on the subtitle artifact": func(p map[string]any) {
			p["subtitle"].(map[string]any)["artifact"] = map[string]any{"url": "/stream/" + session + "/subtitles/1.vtt?file_id=42&st=" + secret}
		},
	}
	for name, edit := range cases {
		fc := &fakeCore{}
		got, err := openPlain(fc, mustURL(t, "https://example.com"), planOf(t, "decision_response.json", edit))
		if !errors.Is(err, device.ErrNotRunnable) {
			t.Errorf("%s: error %v, want plan_not_runnable", name, err)
			continue
		}
		if len(fc.routes) != 0 || len(fc.failed) != 1 || got.Staged != nil || got.Failed.Serial == 0 {
			t.Errorf("%s: %d routes staged, failed opens %v, staged %v: want none staged and the open failed once", name, len(fc.routes), fc.failed, got.Staged)
		}
		if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "?") {
			t.Errorf("%s: the error %q holds the value or a query", name, err)
		}
	}
	// A Regular plan passes through unchanged, signed query included.
	fc := &fakeCore{}
	regular := []byte(`{"plan_id":"p","session_id":"s","media_transport":"regular","stream":{"url":"/stream/` + session + `?st=` + secret + `"}}`)
	got, err := openPlain(fc, mustURL(t, "https://example.com"), regular)
	if err != nil || string(got.Plan) != string(regular) || len(fc.failed) != 0 {
		t.Errorf("a Regular plan with st gave %v, plan %s, failed %v, want it unchanged", err, got.Plan, fc.failed)
	}
}

// inventory returns the plan's subtitle inventory entries.
func inventory(p map[string]any) []any { return p["subtitle"].(map[string]any)["inventory"].([]any) }

func TestStreamHeadersGoOnTheStreamResourcesOnly(t *testing.T) {
	fc := &fakeCore{}
	route := http.Header{"Authorization": {"Bearer tok"}, "X-Silo-Device-Id": {"dev"}}
	got, err := Open(context.Background(), fc, mustURL(t, "https://example.com"), planOf(t, "decision_response.json", func(p map[string]any) {
		p["stream"].(map[string]any)["headers"] = map[string]any{"x-plan": "PLANHDRVALUE", "Authorization": "Bearer plan"}
	}), Headers{Route: route})
	if err != nil {
		t.Fatal(err)
	}
	r := fc.routes[0]
	if !reflect.DeepEqual(r.Headers, route) {
		t.Errorf("route headers = %v, want %v", r.Headers, route)
	}
	if want := (http.Header{"X-Plan": {"PLANHDRVALUE"}, "Authorization": {"Bearer plan"}}); !reflect.DeepEqual(r.Resources[0].Headers, want) {
		t.Errorf("stream resource headers = %v, want the plan's own %v", r.Resources[0].Headers, want)
	}
	for i, res := range r.Resources[1:] {
		if res.Headers != nil {
			t.Errorf("resource %d (a subtitle or font) carries headers %v", i+1, res.Headers)
		}
	}
	if got.Resources != len(r.Resources) || got.StreamResources != 1 {
		t.Errorf("Resources %d StreamResources %d, want %d and 1", got.Resources, got.StreamResources, len(r.Resources))
	}
	var out struct {
		Stream struct {
			Headers map[string]any `json:"headers"`
		} `json:"stream"`
	}
	if err := json.Unmarshal(got.Plan, &out); err != nil || out.Stream.Headers == nil || len(out.Stream.Headers) != 0 {
		t.Errorf("the returned plan's stream.headers is %v (%v), want {}", out.Stream.Headers, err)
	}
	if strings.Contains(string(got.Plan), "Bearer") || strings.Contains(string(got.Plan), "PLANHDRVALUE") {
		t.Errorf("the returned plan holds a header value: %s", got.Plan)
	}
}

func TestTheAppsStreamHeadersReplaceThePlansOwn(t *testing.T) {
	plan := func(p map[string]any) { p["stream"].(map[string]any)["headers"] = map[string]any{"X-Plan": "p1"} }
	cases := []struct {
		name string
		hdr  Headers
		want http.Header
	}{
		{"absent keeps the plan's own", Headers{}, http.Header{"X-Plan": {"p1"}}},
		{"given replaces it", Headers{Stream: http.Header{"X-App": {"a"}}, StreamSet: true}, http.Header{"X-App": {"a"}}},
		{"an empty set empties it", Headers{Stream: http.Header{}, StreamSet: true}, nil},
	}
	for _, c := range cases {
		fc := &fakeCore{}
		if _, err := Open(context.Background(), fc, mustURL(t, "https://example.com"), planOf(t, "decision_response.json", plan), c.hdr); err != nil {
			t.Fatal(err)
		}
		if got := fc.routes[0].Resources[0].Headers; !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: stream resource headers = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestAPlanWhoseStreamHeadersCannotBeSentIsNotRunnable(t *testing.T) {
	for name, headers := range map[string]any{
		"a CR in a value": map[string]any{"X-A": "a\r\nb"},
		"a Host name":     map[string]any{"Host": "evil"},
		"a number":        map[string]any{"X-A": 1},
		"not an object":   []any{"X-A"},
		"a repeated name": map[string]any{"x-a": "1", "X-A": "2"},
	} {
		fc := &fakeCore{}
		_, err := openPlain(fc, mustURL(t, "https://example.com"), planOf(t, "decision_response.json", func(p map[string]any) {
			p["stream"].(map[string]any)["headers"] = headers
		}))
		if !errors.Is(err, ErrStreamHeaders) || !errors.Is(err, device.ErrNotRunnable) || len(fc.routes) != 0 || len(fc.failed) != 1 {
			t.Errorf("%s: error %v, %d routes, failed %v, want plan_not_runnable with no stage and one failed open", name, err, len(fc.routes), fc.failed)
		}
		if err != nil && (strings.Contains(err.Error(), "evil") || strings.Contains(err.Error(), "\r")) {
			t.Errorf("%s: the error holds a header value: %q", name, err)
		}
	}
}

func TestAnHLSPlanGivesTwoStreamResources(t *testing.T) {
	fc := &fakeCore{}
	got, err := openPlain(fc, mustURL(t, "https://example.com"), planOf(t, "learned-limit-decision_response.json", nil))
	if err != nil {
		t.Fatal(err)
	}
	if got.StreamResources != 2 {
		t.Errorf("StreamResources = %d, want the master and the segment directory", got.StreamResources)
	}
}

func TestRegularPlanOpensARegularRouteAndPassesThrough(t *testing.T) {
	fc := &fakeCore{}
	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "protocol_v3", "native-decision_response.json"))
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		PlaybackPlan json.RawMessage `json:"playback_plan"`
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	got, err := openPlain(fc, mustURL(t, "https://example.com"), d.PlaybackPlan)
	if err != nil {
		t.Fatal(err)
	}
	want := device.Route{ID: "plan:a680c35d1e3530c72145adb0d10eab2e", NeedKbps: 8000, Regular: true}
	if len(fc.routes) != 1 || !reflect.DeepEqual(fc.routes[0], want) {
		t.Errorf("routes opened = %+v, want one %+v", fc.routes, want)
	}
	if got.Executor != ExecutorApp || string(got.Plan) != string(d.PlaybackPlan) {
		t.Errorf("a regular plan must come back unchanged with executor app; executor %q, plan changed %v", got.Executor, string(got.Plan) != string(d.PlaybackPlan))
	}
}

func TestNeedAndPacingComeFromThePlan(t *testing.T) {
	cases := []struct {
		fixture string
		need    int64
		paced   bool
	}{
		{"decision_response.json", 8000, false},
		{"learned-limit-decision_response.json", 3608, true},
		{"hls-subtitle-rendition-decision_response.json", 2000, true},
	}
	for _, c := range cases {
		fc := &fakeCore{}
		if _, err := openPlain(fc, mustURL(t, "https://example.com"), planOf(t, c.fixture, nil)); err != nil {
			t.Errorf("%s: %v", c.fixture, err)
			continue
		}
		if r := fc.routes[0]; r.NeedKbps != c.need || r.Paced != c.paced {
			t.Errorf("%s: need %d paced %v, want need %d paced %v", c.fixture, r.NeedKbps, r.Paced, c.need, c.paced)
		}
	}
}

func TestInputThatIsNoPlanIsInvalid(t *testing.T) {
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "protocol_v3", name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	cases := map[string][]byte{
		"an error response":          read("error_response.json"),
		"a capability response":      read("capability_response.json"),
		"text":                       []byte("not json"),
		"an array":                   []byte("[]"),
		"two values":                 []byte(`{"plan_id":"p","session_id":"s"}{}`),
		"a plan with no session":     []byte(`{"plan_id":"p"}`),
		"an unknown media_transport": []byte(`{"plan_id":"p","session_id":"s","media_transport":"relay"}`),
	}
	for name, raw := range cases {
		fc := &fakeCore{}
		if _, err := openPlain(fc, mustURL(t, "https://example.com"), raw); !errors.Is(err, device.ErrInvalid) {
			t.Errorf("%s: error %v, want invalid_argument", name, err)
		}
		if len(fc.routes) != 0 {
			t.Errorf("%s: opened a route", name)
		}
	}
}

func TestACoreRefusalPassesThroughWithoutFailOpen(t *testing.T) {
	fc := &fakeCore{err: device.ErrNotRunnable}
	_, err := openPlain(fc, mustURL(t, "https://example.com"), planOf(t, "decision_response.json", nil))
	if !errors.Is(err, device.ErrNotRunnable) {
		t.Errorf("error %v, want the core's plan_not_runnable", err)
	}
	if len(fc.failed) != 0 {
		t.Errorf("failed opens = %v, want none: the core already raised the route's action", fc.failed)
	}
}

func TestNoErrorTextHoldsAQueryOrAToken(t *testing.T) {
	secret := "SECRETTOKEN"
	cases := map[string]func(p map[string]any){
		"off origin": func(p map[string]any) {
			p["stream"].(map[string]any)["url"] = "https://cdn.example.net/api/v2/stream/x?st=" + secret
		},
		"unknown string": func(p map[string]any) { p["mirror"] = "/stream/" + session + "/o?st=" + secret },
		"bad route":      func(p map[string]any) { p["stream"].(map[string]any)["url"] = "/api/v2/other?st=" + secret },
	}
	for name, edit := range cases {
		_, err := openPlain(&fakeCore{}, mustURL(t, "https://example.com"), planOf(t, "decision_response.json", edit))
		if err == nil || strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "?") {
			t.Errorf("%s: error %q must exist and hold no query or token", name, err)
		}
	}
}

func TestOpenStagesTheRouteAndLeavesItInactive(t *testing.T) {
	fc := &fakeCore{}
	got, err := openPlain(fc, mustURL(t, "https://example.com"), planOf(t, "decision_response.json", nil))
	if err != nil {
		t.Fatal(err)
	}
	if len(fc.staged) != 1 || got.Staged != Staged(fc.staged[0]) || fc.staged[0].activated || fc.staged[0].discarded {
		t.Errorf("staged = %+v, want one stage that Open neither activated nor discarded", fc.staged)
	}
	if got.MediaTransport != "direct" || got.Failed != (device.RouteRef{}) {
		t.Errorf("transport %q failed %+v, want direct and no failed open", got.MediaTransport, got.Failed)
	}
}

func TestAProjectionFailureNamesTheOpenTheCoreFailed(t *testing.T) {
	fc := &fakeCore{}
	got, err := openPlain(fc, mustURL(t, "https://example.com"), planOf(t, "decision_response.json", func(p map[string]any) {
		p["stream"].(map[string]any)["url"] = "https://cdn.example.net/api/v2/stream/x"
	}))
	if !errors.Is(err, device.ErrNotRunnable) {
		t.Fatalf("error %v, want plan_not_runnable", err)
	}
	if got.Staged != nil || got.Failed.ID != got.PlanID || got.Failed.Serial == 0 || got.SessionID != session {
		t.Errorf("Open returned %+v, want the plan's identity, no stage and the failed open's ref", got)
	}
}
