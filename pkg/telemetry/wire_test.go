package telemetry

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// capturedRequest is one HTTP request body as received by a test server.
type capturedRequest struct {
	body            []byte
	contentEncoding string
}

// decodeBatch expands a v2 envelope received over HTTP back into v1-shaped
// payloads, mirroring what the telemetry worker stores. It must be called
// from the test goroutine (it uses require).
func decodeBatch(t *testing.T, body []byte, contentEncoding string) []Payload {
	t.Helper()
	if contentEncoding == "gzip" {
		r, err := gzip.NewReader(bytes.NewReader(body))
		require.NoError(t, err)
		body, err = io.ReadAll(r)
		require.NoError(t, err)
		require.NoError(t, r.Close())
	}
	var env batchEnvelope
	require.NoError(t, json.Unmarshal(body, &env))
	require.Equal(t, batchSchemaVer, env.V)
	return expandEnvelope(env)
}

func expandEnvelope(env batchEnvelope) []Payload {
	out := make([]Payload, 0, len(env.Events))
	for _, e := range env.Events {
		typ := "usage"
		if e.Type == 1 {
			typ = "error"
		}
		out = append(out, Payload{
			V:          schemaVer,
			Ts:         env.Ts + e.Delta,
			LibVersion: env.LibVersion,
			GoVersion:  env.GoVersion,
			OS:         env.OS,
			Arch:       env.Arch,
			Type:       typ,
			Feature:    e.Feature,
			ErrorType:  e.ErrorType,
			ErrorHash:  e.ErrorHash,
			Context:    e.Context,
		})
	}
	return out
}

// canonicalBatch is the 10-event batch used for before/after byte counts:
// 8 usage events and 2 error events, 37-41ms apart, as a real flush sees.
func canonicalBatch() []Payload {
	base := int64(1735689600000)
	shared := Payload{
		V:          schemaVer,
		LibVersion: "1.0.0",
		GoVersion:  "go1.27.5",
		OS:         "darwin",
		Arch:       "arm64",
	}
	features := []string{"SMA", "EMA", "RSI", "MACD", "BollingerBands", "Stochastic", "VWAP", "ATR"}
	contexts := []map[string]string{
		{"window": "20"}, {"period": "14"}, {"window": "9"}, nil,
		{"window": "20"}, nil, {"session": "daily"}, nil,
	}
	batch := make([]Payload, 0, 10)
	for i, feature := range features {
		p := shared
		p.Ts = base + int64(i*37)
		p.Type = "usage"
		p.Feature = feature
		p.Context = contexts[i]
		batch = append(batch, p)
	}
	for j := 0; j < 2; j++ {
		p := shared
		p.Ts = base + 1000 + int64(j*41)
		p.Type = "error"
		p.ErrorType = "*errors.errorString"
		p.ErrorHash = "a1b2c3d4e5f6a1b2"
		p.Context = map[string]string{"indicator": "EMA"}
		batch = append(batch, p)
	}
	return batch
}

// TestWireSizeBatchVsSingle is the byte-count harness: it simulates the old
// encoding (one full JSON body per event) against the v2 batch envelope for
// the canonical 10-event batch, and prints before/after sizes.
func TestWireSizeBatchVsSingle(t *testing.T) {
	batch := canonicalBatch()

	oldBytes := 0
	for _, p := range batch {
		body, err := json.Marshal(p)
		require.NoError(t, err)
		oldBytes += len(body)
	}

	newBody, err := marshalBatch(batch)
	require.NoError(t, err)
	gzipped, err := gzipBytes(newBody)
	require.NoError(t, err)

	plainPct := 100 * float64(oldBytes-len(newBody)) / float64(oldBytes)
	gzipPct := 100 * float64(oldBytes-len(gzipped)) / float64(oldBytes)
	t.Logf("wire bytes, canonical 10-event batch: v1 single-event bodies total=%d (%d POSTs), "+
		"v2 batch plain=%d (-%.1f%%, 1 POST), v2 batch gzip=%d (-%.1f%%)",
		oldBytes, len(batch), len(newBody), plainPct, len(gzipped), gzipPct)

	singleBody, err := marshalBatch(batch[:1])
	require.NoError(t, err)
	singleGzip, err := gzipBytes(singleBody)
	require.NoError(t, err)
	t.Logf("single-event v2 body plain=%d gzip=%d (gzip sent only when smaller)", len(singleBody), len(singleGzip))

	require.LessOrEqual(t, len(newBody)*2, oldBytes, "v2 plain batch should be at least 50%% smaller than v1 bodies")
	assert.Less(t, len(gzipped), len(newBody), "gzip should shrink the canonical 10-event batch")

	// The v2 encoding must round-trip to exactly the original events.
	var env batchEnvelope
	require.NoError(t, json.Unmarshal(newBody, &env))
	require.Equal(t, batch, expandEnvelope(env))
}

// TestBatchFlushSinglePost reports 10 usage events through the public API
// and expects exactly one HTTP request carrying all of them.
func TestBatchFlushSinglePost(t *testing.T) {
	var requests atomic.Int64
	received := make(chan capturedRequest, 1)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests.Add(1)
		received <- capturedRequest{body: body, contentEncoding: r.Header.Get("Content-Encoding")}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer ts.Close()

	Enable(ts.URL, "")
	defer Disable()

	features := []string{"SMA", "EMA", "RSI", "MACD", "BollingerBands", "Stochastic", "VWAP", "ATR", "EMA", "SMA"}
	for _, feature := range features {
		ReportUsage(feature, map[string]string{"window": "20"})
	}

	select {
	case c := <-received:
		assert.Equal(t, "gzip", c.contentEncoding, "a 10-event batch should be gzipped (see wire-size test)")
		payloads := decodeBatch(t, c.body, c.contentEncoding)
		require.Len(t, payloads, 10)
		for i, p := range payloads {
			assert.Equal(t, "usage", p.Type)
			assert.Equal(t, features[i], p.Feature)
			assert.Equal(t, libVersion, p.LibVersion)
			assert.Equal(t, runtime.Version(), p.GoVersion)
			assert.Equal(t, runtime.GOOS, p.OS)
			assert.Equal(t, runtime.GOARCH, p.Arch)
			assert.Equal(t, "20", p.Context["window"])
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timeout waiting for telemetry batch")
	}

	// Disable waits for the flush loop, so every POST it will ever make for
	// this batch has completed by now.
	Disable()
	assert.Equal(t, int64(1), requests.Load())
}

func TestEncodeBatchesSplitsOnSharedFieldChange(t *testing.T) {
	base := int64(1735689600000)
	mk := func(os string, dt int64, feature string) Payload {
		return Payload{
			V: schemaVer, Ts: base + dt, LibVersion: "1.0.0", GoVersion: "go1.27.5",
			OS: os, Arch: "arm64", Type: "usage", Feature: feature,
		}
	}
	batch := []Payload{mk("darwin", 0, "SMA"), mk("linux", 10, "EMA"), mk("linux", 25, "RSI")}

	bodies := encodeBatches(batch)
	require.Len(t, bodies, 2)

	var first, second batchEnvelope
	require.NoError(t, json.Unmarshal(bodies[0], &first))
	require.NoError(t, json.Unmarshal(bodies[1], &second))
	assert.Equal(t, []Payload{batch[0]}, expandEnvelope(first))
	assert.Equal(t, batch[1:], expandEnvelope(second))
}
