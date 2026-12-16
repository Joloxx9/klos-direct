package silodirect

import (
	"encoding/json"
	"net/http"

	"github.com/Silo-Server/silo-direct/internal/mediaauth"
)

// mediaAuthorization is the app's MediaAuthorization, checked: the account bearer the
// gateway sends on Direct media and probe requests, and the headers that stream
// requests carry beside it.
type mediaAuthorization struct {
	bearer string
	// stream replaces the stream headers when streamSet; an empty set empties them.
	stream    http.Header
	streamSet bool
}

// parseAuthorization reads MediaAuthorization JSON, {"bearer":"<token>","stream_headers":{"<name>":"<value>"}}.
// stream_headers absent or null keeps the current set; {} empties it. A refusal is
// invalid_argument with a detail that names the field and never holds the value.
func parseAuthorization(s string) (mediaAuthorization, error) {
	var in struct {
		Bearer        string          `json:"bearer"`
		StreamHeaders json.RawMessage `json:"stream_headers"`
	}
	if err := json.Unmarshal([]byte(s), &in); err != nil {
		return mediaAuthorization{}, invalid("the media authorization is not the expected JSON")
	}
	if err := mediaauth.Bearer(in.Bearer); err != nil {
		return mediaAuthorization{}, invalid(err.Error())
	}
	a := mediaAuthorization{bearer: in.Bearer}
	if len(in.StreamHeaders) == 0 || string(in.StreamHeaders) == "null" {
		return a, nil
	}
	// A pointer tells a null member from an empty string: the schema allows only strings.
	var members map[string]*string
	if err := json.Unmarshal(in.StreamHeaders, &members); err != nil {
		return mediaAuthorization{}, invalid("the stream headers are an object of strings")
	}
	m := make(map[string]string, len(members))
	for name, v := range members {
		if v == nil {
			return mediaAuthorization{}, invalid("the stream headers are an object of strings")
		}
		m[name] = *v
	}
	h, err := mediaauth.StreamHeaders(m)
	if err != nil {
		return mediaAuthorization{}, invalid(err.Error())
	}
	a.stream, a.streamSet = h, true
	return a, nil
}

// routeHeaders returns what every request of a Direct route or probe carries: the
// bearer, and the device ID, which survives every update.
func (c *Client) routeHeaders(a mediaAuthorization) http.Header {
	return mediaauth.Route(a.bearer, c.deviceID)
}

// UpdateAuthorization gives a live open a new media authorization, as when the app's
// token refreshes: MediaAuthorization JSON, taking effect on requests that start after
// the call. stream_headers absent or null keeps the stream's headers, {} empties them
// and an object replaces them; the device ID header stays in every case. It returns
// stale for a handle that is not live, and does nothing for a regular plan, whose
// requests the app signs itself.
func (c *Client) UpdateAuthorization(handle, authorization string) error {
	if c.closed.Load() {
		return errClosed
	}
	a, err := parseAuthorization(authorization)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	// Close may have come after the check above and emptied the maps.
	if c.closed.Load() {
		return errClosed
	}
	o, ok := c.live[handle]
	if !ok {
		return errStale
	}
	if o.regular {
		return nil
	}
	var resources []http.Header
	if a.streamSet {
		// One element per resource of the route: the stream's new set on the stream
		// resources, nil, which keeps them, on the rest.
		resources = make([]http.Header, o.resources)
		for i := 0; i < o.streamResources; i++ {
			resources[i] = a.stream.Clone()
		}
	}
	return coded(c.core.SetRouteHeaders(o.ref, c.routeHeaders(a), resources))
}
