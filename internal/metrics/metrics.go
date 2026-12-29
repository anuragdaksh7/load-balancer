// Package metrics records per-server traffic and exposes it in the Prometheus text format.
package metrics

import (
	"bytes"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"
)

var buckets = []float64{0.005, 0.01, 0.05, 0.1, 0.5, 1, 2.5, 5, 10}

type serverStats struct {
	address      string
	healthy      bool
	inFlight     int
	codes        map[int]uint64
	bucketCounts []uint64
	durationSum  float64
	count        uint64
}

type Metrics struct {
	mu        sync.Mutex
	servers   []*serverStats
	byAddress map[string]*serverStats
	noHealthy uint64
}

func New(addresses []string) *Metrics {
	m := &Metrics{byAddress: map[string]*serverStats{}}
	for _, address := range addresses {
		if m.byAddress[address] != nil {
			continue
		}
		s := &serverStats{
			address:      address,
			codes:        map[int]uint64{},
			bucketCounts: make([]uint64, len(buckets)),
		}
		m.servers = append(m.servers, s)
		m.byAddress[address] = s
	}
	return m
}

func (m *Metrics) SetHealthy(address string, healthy bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.byAddress[address].healthy = healthy
}

// NoHealthyServer counts a request rejected because no server was available.
func (m *Metrics) NoHealthyServer() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.noHealthy++
}

// Serve runs next and records its outcome against address.
func (m *Metrics) Serve(address string, next http.Handler, w http.ResponseWriter, r *http.Request) {
	rec := &statusRecorder{ResponseWriter: w, code: http.StatusOK}
	start := time.Now()
	m.begin(address)
	// Deferred because ReverseProxy panics when a response is cut off midway.
	defer func() { m.end(address, rec.code, time.Since(start)) }()
	next.ServeHTTP(rec, r)
}

func (m *Metrics) begin(address string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.byAddress[address].inFlight++
}

func (m *Metrics) end(address string, code int, elapsed time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()

	s := m.byAddress[address]
	seconds := elapsed.Seconds()
	s.inFlight--
	s.codes[code]++
	s.count++
	s.durationSum += seconds
	for i, limit := range buckets {
		if seconds <= limit {
			s.bucketCounts[i]++
		}
	}
}

func (m *Metrics) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	body := m.render()
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.Write(body)
}

func (m *Metrics) render() []byte {
	m.mu.Lock()
	defer m.mu.Unlock()

	var b bytes.Buffer
	header := func(name, kind, help string) {
		fmt.Fprintf(&b, "# HELP %s %s\n# TYPE %s %s\n", name, help, name, kind)
	}

	header("lb_requests_total", "counter", "Requests forwarded, by server and status code.")
	for _, s := range m.servers {
		codes := make([]int, 0, len(s.codes))
		for code := range s.codes {
			codes = append(codes, code)
		}
		slices.Sort(codes)
		for _, code := range codes {
			fmt.Fprintf(&b, "lb_requests_total{server=%q,code=\"%d\"} %d\n", s.address, code, s.codes[code])
		}
	}

	header("lb_requests_in_flight", "gauge", "Requests currently being proxied.")
	for _, s := range m.servers {
		fmt.Fprintf(&b, "lb_requests_in_flight{server=%q} %d\n", s.address, s.inFlight)
	}

	header("lb_server_healthy", "gauge", "1 if the server is in rotation, 0 if not.")
	for _, s := range m.servers {
		healthy := 0
		if s.healthy {
			healthy = 1
		}
		fmt.Fprintf(&b, "lb_server_healthy{server=%q} %d\n", s.address, healthy)
	}

	header("lb_no_healthy_server_total", "counter", "Requests rejected because no server was healthy.")
	fmt.Fprintf(&b, "lb_no_healthy_server_total %d\n", m.noHealthy)

	header("lb_request_duration_seconds", "histogram", "Time to proxy a request, including the body.")
	for _, s := range m.servers {
		for i, limit := range buckets {
			fmt.Fprintf(&b, "lb_request_duration_seconds_bucket{server=%q,le=\"%g\"} %d\n", s.address, limit, s.bucketCounts[i])
		}
		fmt.Fprintf(&b, "lb_request_duration_seconds_bucket{server=%q,le=\"+Inf\"} %d\n", s.address, s.count)
		fmt.Fprintf(&b, "lb_request_duration_seconds_sum{server=%q} %g\n", s.address, s.durationSum)
		fmt.Fprintf(&b, "lb_request_duration_seconds_count{server=%q} %d\n", s.address, s.count)
	}

	return b.Bytes()
}

type statusRecorder struct {
	http.ResponseWriter
	code int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.code = code
	r.ResponseWriter.WriteHeader(code)
}

// Unwrap keeps flushing and websocket upgrades working through the wrapper.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
