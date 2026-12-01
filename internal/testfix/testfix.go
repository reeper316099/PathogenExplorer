// Package testfix records and replays API fixtures. A fixture is one real request and response,
// saved with its URL, method, request body, time and status. Tests replay fixtures through the
// same sources.Getter interface the app uses, so they run offline and deterministically.
package testfix

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/reeper316099/pathogenexplorer/internal/fetch"
	"github.com/reeper316099/pathogenexplorer/internal/netlayer"
)

// Fixture is the on-disk format.
type Fixture struct {
	Source      string          `json:"source"`
	Method      string          `json:"method"`
	URL         string          `json:"url"`
	RequestBody string          `json:"requestBody,omitempty"`
	RecordedAt  time.Time       `json:"recordedAt"`
	Status      int             `json:"status"`
	ErrorKind   string          `json:"errorKind,omitempty"` // netlayer kind for failed requests
	LatencyMs   int64           `json:"latencyMs"`
	Live        bool            `json:"live"` // true = recorded from the real API; false = hand-written
	Body        json.RawMessage `json:"body"`
}

// Key identifies a request: method, URL and a hash of the body.
func Key(method, url string, body []byte) string {
	sum := sha256.Sum256(body)
	return method + " " + url + " " + hex.EncodeToString(sum[:8])
}

// FileName is a stable, filesystem-safe name derived from the request key.
func FileName(source, method, url string, body []byte) string {
	sum := sha256.Sum256([]byte(Key(method, url, body)))
	return source + "_" + hex.EncodeToString(sum[:6]) + ".json"
}

// Dir returns testdata/fixtures/api at the repo root, found relative to this source file so tests
// in any package can use it.
func Dir() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return filepath.Join("testdata", "fixtures", "api")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "testdata", "fixtures", "api")
}

// Load reads every fixture in dir.
func Load(dir string) ([]Fixture, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	out := make([]Fixture, 0, len(paths))
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		var f Fixture
		if err := json.Unmarshal(data, &f); err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(p), err)
		}
		out = append(out, f)
	}
	return out, nil
}

// BodyBytes returns the response body as the API sent it (JSON stays JSON; text was stored as a
// JSON string and is unquoted).
func (f Fixture) BodyBytes() []byte {
	var s string
	if len(f.Body) > 0 && f.Body[0] == '"' && json.Unmarshal(f.Body, &s) == nil {
		return []byte(s)
	}
	return f.Body
}

// Replayer serves fixtures as a sources.Getter. Unknown requests fail loudly with the missing key,
// so a test never silently reaches the network.
type Replayer struct {
	byKey map[string]Fixture
	mu    sync.Mutex
	Miss  []string // requests that had no fixture (for debugging)
}

// NewReplayer indexes fixtures by request key.
func NewReplayer(fs []Fixture) *Replayer {
	r := &Replayer{byKey: map[string]Fixture{}}
	for _, f := range fs {
		r.byKey[Key(f.Method, f.URL, []byte(f.RequestBody))] = f
	}
	return r
}

// Get returns the recorded answer, or the recorded error kind for failed requests.
func (r *Replayer) Get(_ context.Context, _ string, req netlayer.Request) (fetch.Result, error) {
	k := Key(req.Method, req.URL, req.Body)
	f, ok := r.byKey[k]
	if !ok {
		r.mu.Lock()
		r.Miss = append(r.Miss, k)
		r.mu.Unlock()
		return fetch.Result{}, fmt.Errorf("testfix: no fixture for %s", k)
	}
	if f.ErrorKind != "" {
		return fetch.Result{}, &netlayer.Error{Kind: netlayer.Kind(f.ErrorKind), Status: f.Status}
	}
	return fetch.Result{Body: f.BodyBytes(), FetchedAt: f.RecordedAt}, nil
}

// Recorder wraps a live netlayer client and saves every request it makes.
type Recorder struct {
	Net *netlayer.Client
	Dir string
	mu  sync.Mutex
	N   int
}

// Get performs the live request and writes a fixture (including failures, so they replay).
func (r *Recorder) Get(ctx context.Context, source string, req netlayer.Request) (fetch.Result, error) {
	start := time.Now()
	resp, err := r.Net.Do(ctx, req)
	f := Fixture{Source: source, Method: req.Method, URL: req.URL, RequestBody: string(req.Body),
		RecordedAt: start.UTC(), LatencyMs: time.Since(start).Milliseconds(), Live: true, Body: json.RawMessage("null")}
	if err != nil {
		var ne *netlayer.Error
		if k := netlayer.KindOf(err); k == netlayer.KindNotFound || k == netlayer.KindBadResponse {
			if asNE(err, &ne) {
				f.Status, f.ErrorKind = ne.Status, string(ne.Kind)
				if werr := r.write(f); werr != nil {
					return fetch.Result{}, werr
				}
			}
		}
		return fetch.Result{}, err
	}
	f.Status = resp.Status
	if json.Valid(resp.Body) {
		f.Body = resp.Body
	} else {
		quoted, qerr := json.Marshal(string(resp.Body))
		if qerr != nil {
			return fetch.Result{}, qerr
		}
		f.Body = quoted
	}
	if werr := r.write(f); werr != nil {
		return fetch.Result{}, werr
	}
	return fetch.Result{Body: resp.Body, FetchedAt: resp.FetchedAt}, nil
}

// asNE is errors.As specialized to *netlayer.Error (kept tiny for readability above).
func asNE(err error, target **netlayer.Error) bool {
	ne, ok := err.(*netlayer.Error) //nolint:errorlint // netlayer returns *Error directly, never wrapped
	if ok {
		*target = ne
	}
	return ok
}

// write saves one fixture as indented JSON.
func (r *Recorder) write(f Fixture) error {
	data, err := json.MarshalIndent(f, "", " ")
	if err != nil {
		return err
	}
	name := FileName(f.Source, f.Method, f.URL, []byte(f.RequestBody))
	r.mu.Lock()
	defer r.mu.Unlock()
	r.N++
	return os.WriteFile(filepath.Join(r.Dir, name), append(data, '\n'), 0o600)
}

// Describe is a short label for reports ("ncbi GET …/taxonomy/taxon/562/dataset_report").
func (f Fixture) Describe() string {
	u := f.URL
	if i := strings.Index(u, "?"); i > 0 && len(u) > 110 {
		u = u[:i] + "?…"
	}
	return f.Source + " " + f.Method + " " + u
}
