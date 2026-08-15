package api_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"shield/internal/api"
	"shield/internal/brief"
	"shield/internal/drive"
	"shield/internal/errs"
	"shield/internal/model"
	"shield/internal/probe"
	"shield/internal/report"
	"shield/internal/seed"
	"shield/internal/store"
	"shield/internal/sweep"
	"shield/internal/tally"
)

// newServer builds a server on the demo data set.
func newServer(t *testing.T) (*api.Server, *store.Store) {
	t.Helper()
	st := store.New()
	if err := seed.Load(st); err != nil {
		t.Fatalf("load the demo data set: %v", err)
	}
	drives := drive.New(st)
	tallies := tally.New(st)
	briefs := brief.New(st)
	sweeps := sweep.New(st, 0)
	probes := probe.NewRunner(st, func(ctx context.Context, reach model.Reach, number int) (int, error) {
		if err := ctx.Err(); err != nil {
			return 0, errs.Wrap(errs.CodeCancelled, err, "check ring %d", number)
		}
		findings := 0
		if !reach.SafeCover() {
			findings++
		}
		if reach.Restricted {
			findings++
		}
		if reach.Ground == model.GroundRock {
			findings++
		}
		return findings, nil
	}, probe.Config{})

	return api.NewServer(api.Deps{
		Store:  st,
		Drive:  drives,
		Tally:  tallies,
		Brief:  briefs,
		Sweep:  sweeps,
		Probe:  probes,
		Report: report.New(st, tallies, drives, briefs),
	}), st
}

// do runs one request against the server.
func do(t *testing.T, server *api.Server, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	return rec
}

// getJSON runs a GET and decodes the response into target.
func getJSON(t *testing.T, server *api.Server, path string, target any) *httptest.ResponseRecorder {
	t.Helper()
	rec := do(t, server, http.MethodGet, path, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s answered %d: %s", path, rec.Code, rec.Body.String())
	}
	if target != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), target); err != nil {
			t.Fatalf("GET %s: decode %s: %v", path, rec.Body.String(), err)
		}
	}
	return rec
}

// postJSON runs a POST and insists on a status code.
func postJSON(t *testing.T, server *api.Server, path, body string, want int, target any) *httptest.ResponseRecorder {
	t.Helper()
	rec := do(t, server, http.MethodPost, path, body)
	if rec.Code != want {
		t.Fatalf("POST %s answered %d, want %d: %s", path, rec.Code, want, rec.Body.String())
	}
	if target != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), target); err != nil {
			t.Fatalf("POST %s: decode %s: %v", path, rec.Body.String(), err)
		}
	}
	return rec
}

// errorBody is the shape the server writes for a failure.
type errorBody struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

// decodeError decodes a failure response.
func decodeError(t *testing.T, rec *httptest.ResponseRecorder) errorBody {
	t.Helper()
	var body errorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode the failure %s: %v", rec.Body.String(), err)
	}
	return body
}

// listBody is the shape the server writes for a listing.
type listBody struct {
	Count int             `json:"count"`
	Items json.RawMessage `json:"items"`
}

// fields decodes a response into its top level fields, leaving every value as the
// raw bytes that went over the wire.
func fields(t *testing.T, rec *httptest.ResponseRecorder) map[string]json.RawMessage {
	t.Helper()
	out := map[string]json.RawMessage{}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	return out
}
