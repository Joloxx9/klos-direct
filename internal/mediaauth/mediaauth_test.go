package mediaauth

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestBearer(t *testing.T) {
	ok := []string{"a", "abc.DEF-123_~+/=", strings.Repeat("x", MaxBearer), "!", "~"}
	bad := []string{"", "has space", "tab\t", "line\n", "café", "\x7f", strings.Repeat("x", MaxBearer+1)}
	for _, s := range ok {
		if err := Bearer(s); err != nil {
			t.Errorf("Bearer(%.20q) = %v, want nil", s, err)
		}
	}
	for _, s := range bad {
		if err := Bearer(s); err == nil {
			t.Errorf("Bearer(%.20q) = nil, want a refusal", s)
		} else if s != "" && strings.Contains(err.Error(), s) {
			t.Errorf("the refusal holds the value: %q", err)
		}
	}
}

func TestValue(t *testing.T) {
	for _, s := range []string{"", "plain", "with\ttab", "café", strings.Repeat("v", MaxValue)} {
		if err := Value(s); err != nil {
			t.Errorf("Value(%.20q) = %v, want nil", s, err)
		}
	}
	for _, s := range []string{"a\rb", "a\nb", "a\x00b", "a\x01b", "\x7f", strings.Repeat("v", MaxValue+1)} {
		if err := Value(s); err == nil {
			t.Errorf("Value(%.20q) = nil, want a refusal", s)
		}
	}
	if err := DeviceID("device\n1"); err == nil || strings.Contains(err.Error(), "device\n1") {
		t.Errorf("DeviceID with LF gave %v, want a refusal that does not hold the value", err)
	}
}

func TestName(t *testing.T) {
	for _, n := range []string{"X-Token", "x-token", "Authorization", "Range", "X_a.b~c"} {
		if err := Name(n); err != nil {
			t.Errorf("Name(%q) = %v, want nil", n, err)
		}
	}
	for _, n := range []string{"", "X Token", "X:Token", "X-Tok\x00en", "Host", "host", "Content-Length", "Cookie", "x-silo-device-id", "Connection", "Transfer-Encoding", "te", "Upgrade", "Proxy-Authorization", "café"} {
		if err := Name(n); err == nil {
			t.Errorf("Name(%q) = nil, want a refusal", n)
		}
	}
}

func TestStreamHeaders(t *testing.T) {
	got, err := StreamHeaders(map[string]string{"x-token": "a", "X-Other": "b"})
	if err != nil || !reflect.DeepEqual(got, http.Header{"X-Token": {"a"}, "X-Other": {"b"}}) {
		t.Errorf("StreamHeaders = %v, %v, want canonical names", got, err)
	}
	if empty, err := StreamHeaders(map[string]string{}); err != nil || empty == nil || len(empty) != 0 {
		t.Errorf("an empty set gave %v, %v, want a non-nil empty header", empty, err)
	}
	if empty, err := StreamHeaders(nil); err != nil || empty == nil {
		t.Errorf("a nil map gave %v, %v, want a non-nil empty header", empty, err)
	}
	for name, m := range map[string]map[string]string{
		"a repeated name":   {"x-a": "1", "X-A": "2"},
		"a bad name":        {"Host": "h"},
		"a bad value":       {"X-A": "a\r\nb"},
		"an oversize value": {"X-A": strings.Repeat("v", MaxValue+1)},
	} {
		if _, err := StreamHeaders(m); err == nil {
			t.Errorf("%s: no refusal", name)
		}
	}
}

func TestRouteCarriesTheBearerAndTheDeviceID(t *testing.T) {
	want := http.Header{"Authorization": {"Bearer tok"}, "X-Silo-Device-Id": {"dev-1"}}
	if got := Route("tok", "dev-1"); !reflect.DeepEqual(got, want) {
		t.Errorf("Route = %v, want %v", got, want)
	}
}
