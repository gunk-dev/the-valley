package main

import (
	"context"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"the-valley/web/export"
)

// A body's time is its floor and a second for each 256 KiB, up to the cap,
// and no size makes it less than the floor or overflows it.
func TestABodysTimeGrowsWithItsSize(t *testing.T) {
	const mib = 1 << 20
	for _, c := range []struct {
		name string
		size int64
		want time.Duration
	}{
		{"negative", -1, 2 * time.Minute},
		{"the least", math.MinInt64, 2 * time.Minute},
		{"empty", 0, 2 * time.Minute},
		{"part of a second's bytes", 128 << 10, 2*time.Minute + 500*time.Millisecond},
		{"a small export.json", 2 * mib, 2*time.Minute + 8*time.Second},
		{"a medium bundle", 25 * mib, 3*time.Minute + 40*time.Second},
		{"a second below the cap", 420*mib - 256<<10, 30*time.Minute - time.Second},
		{"at the cap", 420 * mib, 30 * time.Minute},
		{"past the cap", 4096 * mib, 30 * time.Minute},
		{"the greatest", math.MaxInt64, 30 * time.Minute},
	} {
		if got := bodyTimeoutFor(c.size); got != c.want {
			t.Errorf("%s: a body of %d bytes may take %s, want %s", c.name, c.size, got, c.want)
		}
	}
}

// The client closes connections a pass leaves idle, probes the ones it
// uses, and follows no redirect.
func TestTheClientKeepsNoDeadConnection(t *testing.T) {
	c := newClient()
	tr, ok := c.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("the client's transport is a %T", c.Transport)
	}
	if tr.HTTP2 == nil {
		t.Fatal("the transport has no HTTP/2 settings")
	}
	for _, d := range []struct {
		name      string
		got, want time.Duration
	}{
		{"IdleConnTimeout", tr.IdleConnTimeout, 15 * time.Second},
		{"HTTP2.SendPingTimeout", tr.HTTP2.SendPingTimeout, 30 * time.Second},
		{"HTTP2.PingTimeout", tr.HTTP2.PingTimeout, 15 * time.Second},
		{"ResponseHeaderTimeout", tr.ResponseHeaderTimeout, commitTimeout},
	} {
		if d.got != d.want {
			t.Errorf("%s is %s, want %s", d.name, d.got, d.want)
		}
	}
	if !tr.ForceAttemptHTTP2 {
		t.Error("the transport does not attempt HTTP/2")
	}

	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("the client followed a redirect")
	}))
	defer elsewhere.Close()
	redirects := httptest.NewServer(http.RedirectHandler(elsewhere.URL, http.StatusTemporaryRedirect))
	defer redirects.Close()
	res, err := c.Post(redirects.URL, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusTemporaryRedirect {
		t.Errorf("a redirect was answered with %s", res.Status)
	}
}

// firstPutTimesOut is the client's transport, with the first PUT's timeout
// shortened to one a test can wait for.
type firstPutTimesOut struct {
	*http.Transport
	once sync.Once
}

func (f *firstPutTimesOut) RoundTrip(req *http.Request) (*http.Response, error) {
	first := false
	if req.Method == http.MethodPut {
		f.once.Do(func() { first = true })
	}
	if !first {
		return f.Transport.RoundTrip(req)
	}
	ctx, cancel := context.WithTimeout(req.Context(), 500*time.Millisecond)
	defer cancel()
	return f.Transport.RoundTrip(req.WithContext(ctx))
}

// An upload whose first PUT the receiver never answers times out, and the
// retry sends the body over a new HTTP/2 connection. The pause between
// them is the real one, since it is what ends the stream that timed out.
func TestATimedOutBodyIsRetriedOnANewConnection(t *testing.T) {
	v := &testValley{t: t, state: filepath.Join(t.TempDir(), "state")}
	rv := newReceiver(t, v)
	var mu sync.Mutex
	var puts []string // the connection each PUT came over
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor != 2 {
			t.Errorf("%s %s came over %s", r.Method, r.URL.Path, r.Proto)
		}
		if r.Method == http.MethodPut {
			mu.Lock()
			puts = append(puts, r.RemoteAddr)
			stall := len(puts) == 1
			mu.Unlock()
			if stall {
				<-r.Context().Done()
				return
			}
		}
		rv.ServeHTTP(w, r)
	}))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()

	client := newClient()
	tr := client.Transport.(*http.Transport)
	tr.TLSClientConfig = server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	client.Transport = &firstPutTimesOut{Transport: tr}
	defer client.CloseIdleConnections()
	p := &publisher{
		cfg: config{state: v.state, instance: instanceName, destination: destination, receiver: server.URL,
			maxBundles: 1 << 20, maxStorage: 1 << 20},
		cache: filepath.Join(t.TempDir(), "valley-web-publish"), signer: instanceName + "/web-export", token: rv.token,
		client: client, now: time.Now, sleep: sleepContext, stdout: io.Discard, stderr: io.Discard,
	}
	if err := os.MkdirAll(v.state, 0o700); err != nil {
		t.Fatal(err)
	}
	var err error
	if p.key, err = p.loadKey(); err != nil {
		t.Fatal(err)
	}
	e := &export.Export{Schema: export.Schema, Collected: "2000-01-01T00:00:00Z", Projects: []export.Project{}}
	data, err := e.Encode()
	if err != nil {
		t.Fatal(err)
	}
	digest, err := e.Digest()
	if err != nil {
		t.Fatal(err)
	}

	if err := p.upload(context.Background(), &reading{export: e, json: data}, digest, acknowledged{}); err != nil {
		t.Fatalf("the upload failed: %v", err)
	}
	sameRequests(t, "the upload", rv.taken(), "manifest", "manifest", "body export.json", "commit")
	mu.Lock()
	defer mu.Unlock()
	if len(puts) != 2 || puts[0] == puts[1] {
		t.Errorf("the PUTs came over the connections %q, want two different ones", puts)
	}
	ack, err := p.readAcknowledged()
	if err != nil {
		t.Fatal(err)
	}
	if ack.Digest != digest || ack.Sequence == 0 {
		t.Errorf("the upload is acknowledged as digest %q, sequence %d, want digest %q", ack.Digest, ack.Sequence, digest)
	}
}
