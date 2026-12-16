package silodirect

import (
	"encoding/json"
	"strconv"

	"github.com/darthShadow/shunpike/device"

	wireplan "github.com/Silo-Server/silo-direct/internal/plan"
)

// planOpen is one plan open the facade tracks, from its stage to its close.
type planOpen struct {
	handle  string
	ref     device.RouteRef
	session string
	regular bool
	// staged is the core's stage until ActivatePlan consumes it; nil once the open is live.
	staged wireplan.Staged
	// activation is the client's activation count when this open went live.
	activation uint64
	// resources is how many resources the route serves, and streamResources how many of
	// them, the first ones, take the stream's headers; UpdateAuthorization needs both.
	resources, streamResources int
}

// handleOf names an open for the app: the core's serial for it, then the plan ID. The
// text is opaque to apps. A reopen of the same plan has another serial, so a late call
// about the old open never reaches the new one.
func handleOf(ref device.RouteRef) string {
	return strconv.FormatUint(ref.Serial, 10) + ":" + ref.ID
}

// StagePlan takes playback_plan JSON and returns PlanRoute JSON, with the handle that
// ActivatePlan, DiscardPlan and ClosePlan take. It makes nothing live: a Direct plan
// comes back with loopback media URLs that serve nothing until ActivatePlan, and
// whatever plays now keeps playing. A regular plan comes back as it came in, with
// executor "app" and the HTTP/1.1 advice of the moment. A plan the bundle cannot run
// directly returns plan_not_runnable with its replan or stop action already raised.
// authorization is MediaAuthorization JSON: the gateway of a Direct plan sends the
// bearer and the device ID on every request of the route, and the stream headers,
// the plan's own unless the authorization gives them, on stream requests; the plan it
// returns has stream.headers emptied. A regular plan takes the authorization but
// sends nothing: the app signs its own requests. callID names the call for Cancel; it
// returns cancelled when a Cancel ends it, and closed after Close.
func (c *Client) StagePlan(callID int64, plan, authorization string) (string, error) {
	if c.closed.Load() {
		return "", errClosed
	}
	auth, err := parseAuthorization(authorization)
	if err != nil {
		return "", err
	}
	ctx, end, err := c.calls.begin(callID)
	if err != nil {
		return "", err
	}
	defer end()
	// Open raises a failed open's action before noteFailed can take the lock, so a
	// successor may go live in between; the activation count says whether one did.
	c.mu.Lock()
	before := c.activations
	c.mu.Unlock()
	opened, err := wireplan.Open(ctx, c.core, c.base, []byte(plan), wireplan.Headers{Route: c.routeHeaders(auth), Stream: auth.stream, StreamSet: auth.streamSet})
	if err != nil {
		c.noteFailed(opened, before)
		return "", coded(err)
	}
	ref := opened.Staged.Ref()
	o := &planOpen{handle: handleOf(ref), ref: ref, session: opened.SessionID, regular: opened.Executor == wireplan.ExecutorApp, staged: opened.Staged,
		resources: opened.Resources, streamResources: opened.StreamResources}
	out := planRoute{Plan: opened.Plan, PlanID: opened.PlanID, Executor: opened.Executor, MediaTransport: opened.MediaTransport, Handle: o.handle}
	// A direct_only device never plays a regular plan outside Local, and its advice
	// would wait for readiness, so it is read only on an automatic device.
	if o.regular && !c.strict.Load() {
		out.RequireHTTP11 = c.core.Advise(ctx).RequireHTTP11
	}
	b, err := json.Marshal(out)
	if err != nil {
		opened.Staged.Discard()
		return "", errInternal
	}
	// A Cancel that came while the stage was made ends it here, before the app has a
	// handle to activate.
	if ctx.Err() != nil {
		opened.Staged.Discard()
		return "", errCancelled
	}
	c.mu.Lock()
	if c.closed.Load() {
		c.mu.Unlock()
		opened.Staged.Discard()
		return "", errClosed
	}
	c.staged[o.handle] = o
	c.mu.Unlock()
	return string(b), nil
}

// noteFailed remembers the open whose failure action the core raised for a plan, so the
// session's next activated open answers it. before is the activation count when the
// plan's open began: when the session's live open went live after that, it is the
// successor and has already passed the point where it would have answered this failure,
// so the failed open closes now.
func (c *Client) noteFailed(opened wireplan.Opened, before uint64) {
	if opened.Failed.Serial == 0 || opened.SessionID == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed.Load() {
		return
	}
	if cur := c.sessions[opened.SessionID]; cur != nil && cur.activation > before {
		c.core.CloseRoute(opened.Failed)
		return
	}
	c.failed[opened.SessionID] = append(c.failed[opened.SessionID], opened.Failed)
}

// ActivatePlan makes a staged plan live: its loopback URLs start to serve, and the
// open it replaces ends. The session's earlier open and every open of the session that
// failed are closed by their refs, so a replan or stop action that a failed open
// raised is answered by its successor. It returns not_ready for a handle with no staged
// plan, a stage that expired or was discarded by the app's suspension, a host change or
// Close, and closed after Close. The staged entry is gone after every result, an error
// included.
func (c *Client) ActivatePlan(handle string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed.Load() {
		return errClosed
	}
	o, ok := c.staged[handle]
	if !ok {
		return errNotReady
	}
	delete(c.staged, handle)
	if err := o.staged.Activate(); err != nil {
		o.staged.Discard()
		return coded(err)
	}
	o.staged = nil
	c.activations++
	o.activation = c.activations
	prev := c.sessions[o.session]
	c.sessions[o.session] = o
	c.live[handle] = o
	if prev != nil && prev != o {
		delete(c.live, prev.handle)
		c.core.CloseRoute(prev.ref)
	}
	for _, f := range c.failed[o.session] {
		c.core.CloseRoute(f)
	}
	delete(c.failed, o.session)
	return nil
}

// DiscardPlan drops a staged plan that the app will not activate. It does nothing for
// a handle with no staged plan.
func (c *Client) DiscardPlan(handle string) {
	c.mu.Lock()
	o, ok := c.staged[handle]
	delete(c.staged, handle)
	c.mu.Unlock()
	if ok {
		o.staged.Discard()
	}
}

// ClosePlan ends the live open that handle names, and no other: the open is closed and
// its session no longer has it. A handle that names no live open does nothing, such as
// one a newer open replaced or one still staged; DiscardPlan drops a staged plan.
func (c *Client) ClosePlan(handle string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	o, ok := c.live[handle]
	if !ok {
		return
	}
	delete(c.live, handle)
	if c.sessions[o.session] == o {
		delete(c.sessions, o.session)
	}
	c.core.CloseRoute(o.ref)
}

// DismissAction retires one pending action as the app has handled or declined it. With
// a plan ID it retires only that plan's entry of a reopen_plans action, and the action
// stays while other plans remain. It closes no open. It returns stale when the action,
// or the plan's entry, is gone.
func (c *Client) DismissAction(actionID, planID string) error {
	return coded(c.core.DismissAction(actionID, planID))
}
