// Package notifyapi is the one place gogogo speaks to the notify engine.
//
// notify runs as a dagnats program inside this process, so the client usually
// talks to its mount through the same http.Handler the router serves -- no
// port, no loopback. An external engine uses the URL form instead. Either way
// the tenant key is a file the program writes on boot, read on first use: the
// composition root mounts the features before the program has started.
package notifyapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
)

// MountPath is where the program is mounted on this process's router. It lives
// here because both the mount and the in-process client must agree on it, and
// neither may import the other.
const MountPath = "/notify"

// errBodyLimit caps the provider error text kept from a failed call.
const errBodyLimit = 300

// Client is a thin tenant-scoped client. It carries no policy: callers decide
// what to send, this only signs the request.
type Client struct {
	baseURL string
	keyPath string // empty when the key was supplied directly
	key     string
	mu      sync.Mutex
	http    *http.Client
}

// New signs with an explicit key. Use it for an external deployment, where the
// operator already holds the key.
func New(baseURL, apiKey string) *Client {
	return &Client{baseURL: normalize(baseURL), key: apiKey, http: &http.Client{Timeout: 10 * time.Second}}
}

// NewInProcess speaks to the engine's handler directly, because the engine runs
// in this process: no port to agree on, no loopback round trip, and the same
// mount the router serves, so the fence and the key check are the ones a real
// client meets. The prefix is the path the program is mounted at: the mount
// passes the request through untouched, so the client names it, and the key
// file is read on first use for the reason the package doc gives.
func NewInProcess(h http.Handler, prefix, keyFile string) *Client {
	return &Client{
		baseURL: strings.TrimRight(prefix, "/"),
		keyPath: keyFile,
		http:    &http.Client{Transport: handlerTransport{h: h}, Timeout: 10 * time.Second},
	}
}

// handlerTransport runs a request against a handler in this process. The path
// is passed through as written: the mount owns its own prefix, exactly as it
// does when a browser reaches it.
type handlerTransport struct{ h http.Handler }

func (t handlerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	t.h.ServeHTTP(rec, req.WithContext(withoutRoutingState(req.Context())))
	return rec.Result(), nil
}

// withoutRoutingState hides a router's routing state from the in-process call.
//
// chi keeps its routing context under chi.RouteCtxKey, and a call made from
// inside one of our handlers inherits it. The engine's router then skips its own
// setup and routes this request as the caller's: the remind endpoint is a POST,
// so every read it made arrived at the engine as POST /v1/notifications and came
// back 405, GET being the method that route allows. The inbox page looked fine
// because its reads were made from a GET. A nil value shadows the key, so the
// assertion on the other side fails and the engine routes a new request, which
// is what this is.
func withoutRoutingState(ctx context.Context) context.Context {
	return context.WithValue(ctx, chi.RouteCtxKey, nil)
}

// normalize accepts a bare host:port and trims the trailing slash.
func normalize(baseURL string) string {
	if !strings.HasPrefix(baseURL, "http://") && !strings.HasPrefix(baseURL, "https://") {
		baseURL = "http://" + baseURL
	}
	return strings.TrimRight(baseURL, "/")
}

// auth resolves the key, caching only a successful read. A missing file is an
// ordinary error, never a cached verdict: the program writes the file during its
// own boot, so the first send can lose that race and the next one must not.
// ReadTenantKey reads the tenant key file the engine writes. It is the one
// place this repo opens that file: the client signs with it, and the console
// broker exchanges it for an operator session, so both get the same validation
// (and internal/server stays free of raw filesystem sinks).
func ReadTenantKey(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("notify: read the tenant key: %w", errors.Join(ErrEngineDown, err))
	}
	key := strings.TrimSpace(string(raw))
	if key == "" {
		return "", errors.New("notify: the tenant key file is empty")
	}
	return key, nil
}

// auth returns the tenant key, reading the file once. The read happens outside
// the lock: it is I/O, and a send that loses the race simply reads the same
// file again.
func (c *Client) auth() (string, error) {
	c.mu.Lock()
	key := c.key
	c.mu.Unlock()
	if key != "" {
		return key, nil
	}
	if c.keyPath == "" {
		return "", errors.New("notify: no tenant key")
	}
	key, err := ReadTenantKey(c.keyPath)
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	c.key = key
	c.mu.Unlock()
	return key, nil
}

// do signs and executes one request whose answer is JSON. `out` may be nil.
func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	resp, err := c.request(ctx, method, path, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if out == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// request signs and sends one call, leaving the body to the caller. A non-2xx
// is an error carrying a bounded slice of the body, because notify's error list
// is the only useful part of a failed call.
func (c *Client) request(ctx context.Context, method, path string, body any) (*http.Response, error) {
	key, err := c.auth()
	if err != nil {
		return nil, err
	}
	var rdr io.Reader
	if body != nil {
		raw, mErr := json.Marshal(body)
		if mErr != nil {
			return nil, mErr
		}
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, rdr)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "ApiKey "+key)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		defer resp.Body.Close()
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, errBodyLimit))
		return nil, &StatusError{Status: resp.StatusCode, Body: strings.TrimSpace(string(msg))}
	}
	return resp, nil
}

// readBodyLimit bounds a slice's answer: a reading is a number, not a page.
const readBodyLimit = 1 << 20

// ErrEngineDown marks the two states that mean "no engine in this build": an
// engine that never wrote its tenant key, and the mount's 503 while the program
// is not running. It is a state the app renders, not an error it shouts about —
// the same rule the other opt-out layers follow.
var ErrEngineDown = errors.New("notify engine is not running")

// IsNotFound reports the engine's 404: the message is not this subscriber's, or
// it is gone. Moving a message that is not there is not a failure — the state
// the caller asked for already holds.
func IsNotFound(err error) bool {
	var se *StatusError
	return errors.As(err, &se) && se.Status == http.StatusNotFound
}

// IsEngineDown reports either state. Callers that render a page check this
// before treating the error as a failure.
func IsEngineDown(err error) bool {
	var se *StatusError
	return errors.Is(err, ErrEngineDown) || (errors.As(err, &se) && se.Status == http.StatusServiceUnavailable)
}

// StatusError is a non-2xx answer. Callers that treat one status as success
// (a 409 on an idempotent create) match on it rather than parsing text.
type StatusError struct {
	Status int
	Body   string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("notify: status %d: %s", e.Status, e.Body)
}

// IsConflict reports whether the call lost an idempotent race: the object the
// caller asked for already exists, which is the outcome it wanted.
func IsConflict(err error) bool {
	var se *StatusError
	return errors.As(err, &se) && se.Status == http.StatusConflict
}

// Step is one step of a workflow definition.
type Step struct {
	StepID        string         `json:"stepId"`
	Type          string         `json:"type"`
	ControlValues map[string]any `json:"controlValues,omitempty"`
}

// Workflow is the create+publish body: notify creates and publishes in one
// call, so a workflow either exists and is runnable or does not exist.
type Workflow struct {
	Name              string `json:"name"`
	TriggerIdentifier string `json:"triggerIdentifier"`
	Steps             []Step `json:"steps"`
}

// EnsureWorkflow creates the workflow, treating "already exists" as success.
// Idempotent so a restart does not need to know whether a previous boot made it.
func (c *Client) EnsureWorkflow(ctx context.Context, w Workflow) error {
	if err := c.do(ctx, http.MethodPost, "/v1/workflows", w, nil); err != nil && !IsConflict(err) {
		return err
	}
	return nil
}

// Subscriber is the app's user as notify sees it: an opaque id plus the address
// the channels need.
type Subscriber struct {
	SubscriberID string `json:"subscriberId"`
	Email        string `json:"email,omitempty"`
	FirstName    string `json:"firstName,omitempty"`
}

// EnsureSubscriber upserts one subscriber, treating "already exists" as success.
func (c *Client) EnsureSubscriber(ctx context.Context, s Subscriber) error {
	if err := c.do(ctx, http.MethodPost, "/v1/subscribers", s, nil); err != nil && !IsConflict(err) {
		return err
	}
	return nil
}

// Trigger is the event that starts a workflow run.
type Trigger struct {
	Name string `json:"name"`
	To   struct {
		SubscriberID string `json:"subscriberId"`
		Email        string `json:"email,omitempty"`
	} `json:"to"`
	Payload       map[string]any `json:"payload,omitempty"`
	TransactionID string         `json:"transactionId,omitempty"`
}

// Get reads one machine-API path relative to the mount and returns the body.
// The caller decodes what it asked for: this package knows the transport, never
// the shape of a slice's answer.
func (c *Client) Get(ctx context.Context, path string) ([]byte, error) {
	if !strings.HasPrefix(path, "/") {
		return nil, fmt.Errorf("notify: path %q must start with /", path)
	}
	resp, err := c.request(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, rerr := io.ReadAll(io.LimitReader(resp.Body, readBodyLimit))
	if rerr != nil {
		return nil, fmt.Errorf("notify: read the answer: %w", rerr)
	}
	return raw, nil
}

// TriggerEvent starts one run. A 2xx means the run was accepted, not that the
// message arrived: notify delivers asynchronously.
func (c *Client) TriggerEvent(ctx context.Context, t Trigger) error {
	return c.do(ctx, http.MethodPost, "/v1/events/trigger", t, nil)
}
