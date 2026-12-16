package conformance

import (
	"context"
	"slices"
	"testing"
)

// The bodies the mock serves for a subtitle and a font.
const (
	subtitleBytes = 12
	fontBytes     = 34
)

// subtitlePlay plays against a mock whose plans carry a subtitle inventory, reads the plan's resources once and stops.
func subtitlePlay(t *testing.T, m *mock, f *fakeFacade) Record {
	t.Helper()
	m.set(func() { m.subs = true })
	script := []Op{{Op: "play", AtS: 0}, {Op: "resources", AtS: 0.3}, {Op: "stop", AtS: 0.6}}
	return RunPlay(context.Background(), m.playConfig(t, script, t.TempDir(), f))
}

func TestPlayResourcesAreReadOverTheGatewayAndRecorded(t *testing.T) {
	m := newMock(t)
	f := m.gatewayFacade(t)
	rec := subtitlePlay(t, m, f)
	want := []Resource{{"subtitle", "direct", 200, subtitleBytes}, {"subtitle", "direct", 200, subtitleBytes}, {"font", "direct", 200, fontBytes}}
	if !rec.Complete || !slices.Equal(rec.Resources, want) {
		t.Errorf("record = %+v, want a complete run with resources %+v", rec, want)
	}
}

func TestPlayResourcesOfARegularPlanAreRegularReads(t *testing.T) {
	m := newMock(t)
	f := &fakeFacade{executor: "app", pending: true}
	rec := subtitlePlay(t, m, f)
	if !rec.Complete || len(rec.Resources) != 3 {
		t.Fatalf("record = %+v, want a complete run with three resources", rec)
	}
	for _, res := range rec.Resources {
		if res.Transport != "regular" || res.Status != 200 {
			t.Errorf("resource = %+v, want a regular read that answered 200", res)
		}
	}
}

func TestPlayResourceThatAnswersAnErrorIsRecordedWithItsStatus(t *testing.T) {
	m := newMock(t)
	m.set(func() { m.fontStatus = 421 })
	f := m.gatewayFacade(t)
	rec := subtitlePlay(t, m, f)
	if !rec.Complete || len(rec.Resources) != 3 || rec.Resources[2].Kind != "font" || rec.Resources[2].Status != 421 {
		t.Errorf("record = %+v, want a complete run whose font resource has status 421", rec)
	}
}

func TestPlayResourceOffTheLoopbackIsNotReadAndRecordsStatusZero(t *testing.T) {
	m := newMock(t)
	f := m.gatewayFacade(t)
	f.leaveURLs = true
	rec := subtitlePlay(t, m, f)
	if len(rec.Resources) != 3 {
		t.Fatalf("record = %+v, want three resources", rec)
	}
	for _, res := range rec.Resources {
		if res.Status != 0 || res.Bytes != 0 {
			t.Errorf("resource = %+v, want status 0 for a URL that is not on the loopback address", res)
		}
	}
}

// claims returns the containers and the subtitle flags a start body claims.
func claims(t *testing.T, start map[string]any) (containers []string, flags map[string]any) {
	t.Helper()
	caps, _ := start["client_capabilities"].(map[string]any)
	list, _ := caps["containers"].([]any)
	for _, c := range list {
		containers = append(containers, c.(string))
	}
	playback, _ := start["client_playback_context"].(map[string]any)
	deliveries, _ := playback["deliveries"].(map[string]any)
	original, _ := deliveries["original_http"].(map[string]any)
	flags, _ = original["subtitles"].(map[string]any)
	return containers, flags
}

func TestClientSubtitlesClaimMKVAndTextSubtitlesAndNothingElseDoes(t *testing.T) {
	for _, on := range []bool{false, true} {
		m := newMock(t)
		req := m.request()
		req.ClientSubtitles = on
		api := NewAPI(req, m.tlsConf, false)
		t.Cleanup(api.Close)
		f := &fakeFacade{executor: "app", pending: true}
		cfg := Config{Request: req, Script: []Op{{Op: "play", AtS: 0}, {Op: "stop", AtS: 0.3}}, StateDir: t.TempDir(), API: api,
			TicketHeader: "Silo-Signaling-Ticket", NodeKeyString: NodeKeyString}
		cfg.NewFacade = func([]byte, Request) (Facade, error) { return f, nil }
		RunPlay(context.Background(), cfg)
		_, _, starts := m.seen()
		if len(starts) != 1 {
			t.Fatalf("client_subtitles=%v: %d starts, want 1", on, len(starts))
		}
		containers, flags := claims(t, starts[0])
		want := []string{"mp4"}
		if on {
			want = append(want, "mkv")
		}
		if !slices.Equal(containers, want) {
			t.Errorf("client_subtitles=%v: containers = %v, want %v", on, containers, want)
		}
		for _, name := range []string{"embedded_text", "sidecar_text", "ass_styling", "font_attachments"} {
			if flags[name] != on {
				t.Errorf("client_subtitles=%v: subtitles.%s = %v", on, name, flags[name])
			}
		}
		for _, name := range []string{"embedded_bitmap", "sidecar_bitmap"} {
			if flags[name] != false {
				t.Errorf("client_subtitles=%v: subtitles.%s = %v, want false", on, name, flags[name])
			}
		}
	}
}

func TestParseScriptRefusesAResourcesOpBeforeAnyPlay(t *testing.T) {
	if _, err := ParseScript([]byte(`[{"op":"resources","at_s":1}]`), "play"); err == nil {
		t.Error("a resources op before any play was accepted")
	}
	if _, err := ParseScript([]byte(`[{"op":"play","at_s":0},{"op":"resources","at_s":1},{"op":"stop","at_s":2}]`), "play"); err != nil {
		t.Errorf("a resources op after a play was refused: %v", err)
	}
}

func TestParseScriptRefusesAResourcesOpInColdMode(t *testing.T) {
	if _, err := ParseScript([]byte(`[{"op":"play","at_s":0},{"op":"resources","at_s":1}]`), "cold"); err == nil {
		t.Error("cold mode accepted a resources op")
	}
}

func TestParseRequestTakesClientSubtitlesAndDefaultsItOff(t *testing.T) {
	on, err := ParseRequest([]byte(`{"origin":"https://example.com","item_id":"i","client_subtitles":true}`))
	if err != nil || !on.ClientSubtitles {
		t.Errorf("ParseRequest with client_subtitles = %+v, %v, want ClientSubtitles true", on, err)
	}
	off, err := ParseRequest([]byte(`{"origin":"https://example.com","item_id":"i"}`))
	if err != nil || off.ClientSubtitles {
		t.Errorf("ParseRequest without it = %+v, %v, want ClientSubtitles false", off, err)
	}
}

func TestRequestBearerIsTheTokenOfABearerAuthorizationHeader(t *testing.T) {
	for _, tc := range []struct {
		headers map[string]string
		want    string
		ok      bool
	}{
		{map[string]string{"Authorization": "Bearer TOKEN"}, "TOKEN", true},
		{map[string]string{"authorization": "bearer TOKEN"}, "TOKEN", true},
		{map[string]string{"Authorization": "Basic TOKEN"}, "", false},
		{map[string]string{"Authorization": "Bearer "}, "", false},
		{map[string]string{"Authorization": "Bearer"}, "", false},
		{nil, "", false},
	} {
		got, ok := Request{Headers: tc.headers}.Bearer()
		if got != tc.want || ok != tc.ok {
			t.Errorf("headers %v: Bearer() = %q, %v, want %q, %v", tc.headers, got, ok, tc.want, tc.ok)
		}
	}
}
