// Package mediaauth checks the credentials an app hands the bundle for media requests:
// the bearer, the stream headers and the device ID. The gateway sends them upstream, so
// a value that the HTTP/3 transport cannot send must fail at the call that took it, not
// in the middle of a play. Every error is fixed text that names the field and never
// holds the value.
package mediaauth

import (
	"errors"
	"net/http"
	"strings"
)

// DeviceHeader is the header that carries the device ID on every media and probe request.
const DeviceHeader = "X-Silo-Device-Id"

const (
	// MaxBearer is the longest bearer the bundle accepts.
	MaxBearer = 8192
	// MaxValue is the longest header value the bundle accepts.
	MaxValue = 8192
)

var (
	errBearer = errors.New("the bearer is 1 to 8192 bytes of visible ASCII")
	errName   = errors.New("a stream header name is not a header the bundle can send")
	errValue  = errors.New("a header value is over 8192 bytes or holds a control byte")
	errRepeat = errors.New("a stream header name repeats")
	errDevice = errors.New("the device ID holds a control byte")
)

// Bearer checks an account bearer: 1 to MaxBearer bytes of visible ASCII (0x21 to 0x7E),
// because the server accepts any non-empty token.
func Bearer(s string) error {
	if len(s) < 1 || len(s) > MaxBearer {
		return errBearer
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 0x21 || s[i] > 0x7e {
			return errBearer
		}
	}
	return nil
}

// DeviceID checks the device ID that goes in a header value.
func DeviceID(s string) error {
	if Value(s) != nil {
		return errDevice
	}
	return nil
}

// Value checks a header value: at most MaxValue bytes and no control byte but a tab.
func Value(s string) error {
	if len(s) > MaxValue {
		return errValue
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x20 && c != '\t' || c == 0x7f {
			return errValue
		}
	}
	return nil
}

// hopByHop are the names a proxy-like hop must not forward; the gateway drops them.
var hopByHop = map[string]bool{
	"Connection": true, "Keep-Alive": true, "Proxy-Authenticate": true, "Proxy-Authorization": true,
	"Proxy-Connection": true, "Te": true, "Trailer": true, "Transfer-Encoding": true, "Upgrade": true,
}

// reserved are the names the bundle sets itself or never lets an app set.
var reserved = map[string]bool{"Host": true, "Content-Length": true, "Cookie": true, DeviceHeader: true}

// Name checks a stream header name: an RFC 9110 token that is not hop-by-hop and not
// one the bundle owns (Host, Content-Length, Cookie, the device ID header).
func Name(name string) error {
	if name == "" {
		return errName
	}
	for i := 0; i < len(name); i++ {
		if !tokenChar(name[i]) {
			return errName
		}
	}
	canon := http.CanonicalHeaderKey(name)
	if hopByHop[canon] || reserved[canon] {
		return errName
	}
	return nil
}

func tokenChar(c byte) bool {
	switch {
	case c >= '0' && c <= '9', c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
		return true
	}
	return strings.IndexByte("!#$%&'*+-.^_`|~", c) >= 0
}

// StreamHeaders checks a set of stream headers and returns it with canonical names. The
// result is never nil, so an empty set is told from an absent one. Two names that
// canonicalize alike are refused, because which one wins would be a guess.
func StreamHeaders(m map[string]string) (http.Header, error) {
	h := make(http.Header, len(m))
	for name, v := range m {
		if err := Name(name); err != nil {
			return nil, err
		}
		if err := Value(v); err != nil {
			return nil, err
		}
		canon := http.CanonicalHeaderKey(name)
		if _, dup := h[canon]; dup {
			return nil, errRepeat
		}
		h[canon] = []string{v}
	}
	return h, nil
}

// Route returns the headers every request of a Direct route or probe carries: the
// account bearer and the device ID. bearer and deviceID are checked by the caller.
func Route(bearer, deviceID string) http.Header {
	h := http.Header{}
	h.Set("Authorization", "Bearer "+bearer)
	h.Set(DeviceHeader, deviceID)
	return h
}
