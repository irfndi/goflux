// Package telemetry provides opt-in anonymized telemetry for the goflux library.
// Users must explicitly call Enable() to activate reporting. No data is sent
// without explicit user consent.
package telemetry

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"sync"
	"time"
)

var libVersion = "dev"

const schemaVer = 1

// batchSchemaVer is the v2 wire envelope: shared fields are sent once per
// flush instead of once per event. The worker accepts both v1 singles and
// v2 batches and stores identical rows for both.
const batchSchemaVer = 2

// Payload represents a single telemetry event.
type Payload struct {
	V          int               `json:"v"`
	Ts         int64             `json:"ts"`
	LibVersion string            `json:"lib_version"`
	GoVersion  string            `json:"go_version"`
	OS         string            `json:"os"`
	Arch       string            `json:"arch"`
	Type       string            `json:"type"`
	Feature    string            `json:"feature,omitempty"`
	ErrorType  string            `json:"error_type,omitempty"`
	ErrorHash  string            `json:"error_hash,omitempty"`
	Context    map[string]string `json:"context,omitempty"`
}

// batchEnvelope is the v2 wire format: one POST per flush, with the fields
// that are identical for every event in the batch (lib/go/os/arch and the
// base timestamp) sent once. Short keys keep per-event bodies small;
// TestWireSizeBatchVsSingle pins the saving against the v1 encoding.
type batchEnvelope struct {
	V          int          `json:"v"`
	LibVersion string       `json:"l"`
	GoVersion  string       `json:"g"`
	OS         string       `json:"o"`
	Arch       string       `json:"a"`
	Ts         int64        `json:"ts"`
	Events     []batchEvent `json:"e"`
}

// batchEvent carries only per-event deltas. Type is 0 for usage and 1 for
// error; Delta is milliseconds from the envelope Ts (omitted when zero).
type batchEvent struct {
	Delta     int64             `json:"d,omitempty"`
	Type      int               `json:"y"`
	Feature   string            `json:"f,omitempty"`
	ErrorType string            `json:"et,omitempty"`
	ErrorHash string            `json:"eh,omitempty"`
	Context   map[string]string `json:"c,omitempty"`
}

// Reporter handles telemetry reporting. A nil Reporter is safe to use
// and silently discards all reports.
type Reporter struct {
	enabled       bool
	endpoint      string
	token         string
	client        *http.Client
	buffer        chan Payload
	wg            sync.WaitGroup
	closeOnce     sync.Once
	closeCh       chan struct{}
	configMu      sync.RWMutex
	sendMu        sync.RWMutex
	closed        bool
	flushInterval time.Duration
	batchSize     int
}

var (
	defaultReporter *Reporter
	mu              sync.RWMutex
)

// Enable activates telemetry reporting to the given endpoint.
// The endpoint should be a URL like "https://goflux-telemetry.your-account.workers.dev/v1/telemetry".
// An optional bearer token can be provided for basic authentication.
func Enable(endpoint, token string) {
	mu.Lock()
	defer mu.Unlock()

	if defaultReporter != nil {
		defaultReporter.Close()
	}

	defaultReporter = &Reporter{
		enabled:       true,
		endpoint:      endpoint,
		token:         token,
		client:        &http.Client{Timeout: 10 * time.Second},
		buffer:        make(chan Payload, 100),
		closeCh:       make(chan struct{}),
		flushInterval: 30 * time.Second,
		batchSize:     10,
	}

	defaultReporter.wg.Add(1)
	go defaultReporter.flushLoop()
}

// Enabled reports whether telemetry is currently active.
func Enabled() bool {
	mu.RLock()
	defer mu.RUnlock()
	return defaultReporter != nil && defaultReporter.enabled
}

// Disable stops telemetry reporting and flushes pending events.
func Disable() {
	mu.Lock()
	defer mu.Unlock()
	if defaultReporter != nil {
		defaultReporter.Close()
		defaultReporter = nil
	}
}

// ReportError reports an error occurrence. The actual error message is hashed
// to protect user privacy. Only the error type and a deterministic hash are sent.
func ReportError(err error, context map[string]string) {
	if err == nil {
		return
	}
	mu.RLock()
	r := defaultReporter
	mu.RUnlock()

	if r == nil || !r.enabled {
		return
	}

	msg := err.Error()
	hash := sha256.Sum256([]byte(msg))

	p := Payload{
		V:          schemaVer,
		Ts:         time.Now().UnixMilli(),
		LibVersion: libVersion,
		GoVersion:  runtime.Version(),
		OS:         runtime.GOOS,
		Arch:       runtime.GOARCH,
		Type:       "error",
		ErrorType:  fmt.Sprintf("%T", err),
		ErrorHash:  hex.EncodeToString(hash[:8]),
		Context:    cloneContext(context),
	}

	r.send(p)
}

// ReportUsage reports that a feature was used. This is useful for understanding
// which indicators, strategies, or utilities are most commonly used.
func ReportUsage(feature string, context map[string]string) {
	mu.RLock()
	r := defaultReporter
	mu.RUnlock()

	if r == nil || !r.enabled {
		return
	}

	p := Payload{
		V:          schemaVer,
		Ts:         time.Now().UnixMilli(),
		LibVersion: libVersion,
		GoVersion:  runtime.Version(),
		OS:         runtime.GOOS,
		Arch:       runtime.GOARCH,
		Type:       "usage",
		Feature:    feature,
		Context:    cloneContext(context),
	}

	r.send(p)
}

func (r *Reporter) send(p Payload) {
	if r == nil {
		return
	}
	r.sendMu.RLock()
	defer r.sendMu.RUnlock()
	if r.closed {
		return
	}
	select {
	case r.buffer <- p:
	default:
		// Buffer full; drop silently to avoid blocking user code.
	}
}

func (r *Reporter) flushLoop() {
	defer r.wg.Done()

	r.configMu.RLock()
	flushInterval := r.flushInterval
	batchSize := r.batchSize
	r.configMu.RUnlock()

	ticker := time.NewTicker(flushInterval)
	defer ticker.Stop()

	batch := make([]Payload, 0, batchSize)

	flush := func() {
		if len(batch) == 0 {
			return
		}
		for _, body := range encodeBatches(batch) {
			r.postBatch(body)
		}
		batch = batch[:0]
	}

	for {
		select {
		case p, ok := <-r.buffer:
			if !ok {
				flush()
				return
			}
			batch = append(batch, p)
			r.configMu.RLock()
			bs := r.batchSize
			r.configMu.RUnlock()
			if len(batch) >= bs {
				flush()
			}
		case <-ticker.C:
			flush()
		case <-r.closeCh:
			flush()
			return
		}
	}
}

// encodeBatches marshals a flush into one or more v2 envelopes. Events are
// grouped into runs that share lib/go/os/arch (in practice a whole flush is
// one run, since every event comes from this process), preserving order.
func encodeBatches(batch []Payload) [][]byte {
	var bodies [][]byte
	for start := 0; start < len(batch); {
		end := start + 1
		for end < len(batch) && sameSharedFields(batch[start], batch[end]) {
			end++
		}
		if body, err := marshalBatch(batch[start:end]); err == nil {
			bodies = append(bodies, body)
		}
		start = end
	}
	return bodies
}

func sameSharedFields(a, b Payload) bool {
	return a.LibVersion == b.LibVersion && a.GoVersion == b.GoVersion && a.OS == b.OS && a.Arch == b.Arch
}

func marshalBatch(group []Payload) ([]byte, error) {
	base := group[0]
	env := batchEnvelope{
		V:          batchSchemaVer,
		LibVersion: base.LibVersion,
		GoVersion:  base.GoVersion,
		OS:         base.OS,
		Arch:       base.Arch,
		Ts:         base.Ts,
		Events:     make([]batchEvent, 0, len(group)),
	}
	for _, p := range group {
		ev := batchEvent{
			Delta:     p.Ts - base.Ts,
			Feature:   p.Feature,
			ErrorType: p.ErrorType,
			ErrorHash: p.ErrorHash,
			Context:   p.Context,
		}
		if p.Type == "error" {
			ev.Type = 1
		}
		env.Events = append(env.Events, ev)
	}
	return json.Marshal(env)
}

func gzipBytes(body []byte) ([]byte, error) {
	var buf bytes.Buffer
	w, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(body); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// postBatch sends one batch envelope in a single POST. Gzip is used only
// when it actually shrinks this body: it pays off once a flush holds
// several events and is around breakeven on single-event bodies (see the
// wire-size test for both measurements).
func (r *Reporter) postBatch(body []byte) {
	data := body
	gzipped := false
	if compressed, err := gzipBytes(body); err == nil && len(compressed) < len(body) {
		data = compressed
		gzipped = true
	}

	req, err := http.NewRequest("POST", r.endpoint, bytes.NewReader(data))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	if gzipped {
		req.Header.Set("Content-Encoding", "gzip")
	}
	if r.token != "" {
		req.Header.Set("Authorization", "Bearer "+r.token)
	}

	resp, err := r.client.Do(req)
	if err != nil {
		return
	}
	_ = resp.Body.Close()
}

// Close shuts down the reporter, flushing pending events.
func (r *Reporter) Close() {
	if r == nil {
		return
	}
	r.closeOnce.Do(func() {
		r.sendMu.Lock()
		r.closed = true
		close(r.closeCh)
		r.sendMu.Unlock()
		r.wg.Wait()
	})
}

func cloneContext(context map[string]string) map[string]string {
	if len(context) == 0 {
		return nil
	}
	clone := make(map[string]string, len(context))
	for key, value := range context {
		clone[key] = value
	}
	return clone
}
