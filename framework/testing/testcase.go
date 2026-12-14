package testing

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"velora-go/framework/database"
	"velora-go/framework/foundation"
)

// TestResponse wraps *httptest.ResponseRecorder with fluent Laravel-style assertions.
type TestResponse struct {
	t        *testing.T
	Recorder *httptest.ResponseRecorder
}

// AssertStatus verifies the HTTP response status code.
func (tr *TestResponse) AssertStatus(expected int) *TestResponse {
	tr.t.Helper()
	if tr.Recorder.Code != expected {
		tr.t.Fatalf("expected status %d, got %d; body=%s", expected, tr.Recorder.Code, tr.Recorder.Body.String())
	}
	return tr
}

// AssertOK asserts status 200.
func (tr *TestResponse) AssertOK() *TestResponse { return tr.AssertStatus(http.StatusOK) }

// AssertCreated asserts status 201.
func (tr *TestResponse) AssertCreated() *TestResponse { return tr.AssertStatus(http.StatusCreated) }

// AssertNoContent asserts status 204.
func (tr *TestResponse) AssertNoContent() *TestResponse { return tr.AssertStatus(http.StatusNoContent) }

// AssertContains asserts the response body contains substring.
func (tr *TestResponse) AssertContains(sub string) *TestResponse {
	tr.t.Helper()
	if !strings.Contains(tr.Recorder.Body.String(), sub) {
		tr.t.Fatalf("expected body to contain %q, got %s", sub, tr.Recorder.Body.String())
	}
	return tr
}

// JSON decodes the response body into map[string]any.
func (tr *TestResponse) JSON() map[string]any {
	tr.t.Helper()
	var out map[string]any
	if err := json.Unmarshal(tr.Recorder.Body.Bytes(), &out); err != nil {
		tr.t.Fatalf("invalid json response: %v (body=%s)", err, tr.Recorder.Body.String())
	}
	return out
}

// TestCase executes HTTP feature tests against an Application without starting a TCP port.
type TestCase struct {
	t     *testing.T
	app   *foundation.Application
	token string
}

// NewTestCase creates a TestCase for app.
func NewTestCase(t *testing.T, app *foundation.Application) *TestCase {
	return &TestCase{t: t, app: app}
}

// ActingAs issues a Sanctum token for user and attaches it to subsequent requests.
func (tc *TestCase) ActingAs(user database.Row) *TestCase {
	tc.t.Helper()
	tok, err := tc.app.Auth().IssueToken(user, "test-suite")
	if err != nil {
		tc.t.Fatalf("failed to issue actingAs token: %v", err)
	}
	tc.token = tok
	return tc
}

// WithToken sets a raw bearer token for subsequent requests.
func (tc *TestCase) WithToken(token string) *TestCase {
	tc.token = token
	return tc
}

// WithoutToken clears the active bearer token.
func (tc *TestCase) WithoutToken() *TestCase {
	tc.token = ""
	return tc
}

func (tc *TestCase) request(method, path string, body any) *TestResponse {
	tc.t.Helper()
	var reader *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			tc.t.Fatalf("failed to marshal request body: %v", err)
		}
		reader = bytes.NewReader(b)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	if tc.token != "" {
		req.Header.Set("Authorization", "Bearer "+tc.token)
	}
	rec := httptest.NewRecorder()
	tc.app.ServeHTTP(rec, req)
	return &TestResponse{t: tc.t, Recorder: rec}
}

func (tc *TestCase) Get(path string) *TestResponse              { return tc.request(http.MethodGet, path, nil) }
func (tc *TestCase) PostJSON(path string, b any) *TestResponse   { return tc.request(http.MethodPost, path, b) }
func (tc *TestCase) PutJSON(path string, b any) *TestResponse    { return tc.request(http.MethodPut, path, b) }
func (tc *TestCase) PatchJSON(path string, b any) *TestResponse  { return tc.request(http.MethodPatch, path, b) }
func (tc *TestCase) Delete(path string) *TestResponse           { return tc.request(http.MethodDelete, path, nil) }
