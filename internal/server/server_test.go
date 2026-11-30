package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"

	"github.com/saulopz/grafuria/internal/session"
)

// newTestServer serves a session with empty folders; origins as in New.
func newTestServer(t *testing.T, origins []string) (*Server, *httptest.Server) {
	t.Helper()
	sess := session.New(t.TempDir(), t.TempDir())
	t.Cleanup(sess.Close)
	srv := New(sess, fstest.MapFS{}, fstest.MapFS{}, origins)
	srv.SetIdentity("abc123")
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go srv.Run(ctx)
	return srv, ts
}

func open(t *testing.T, ts *httptest.Server, path string) *websocket.Conn {
	t.Helper()
	url := "ws" + strings.TrimPrefix(ts.URL, "http") + path
	conn, _, err := websocket.Dial(context.Background(), url, nil)
	if err != nil {
		t.Fatalf("dial %s: %v", path, err)
	}
	conn.SetReadLimit(-1)
	return conn
}

// abandoned runs WaitUntilAbandoned in the background.
func abandoned(srv *Server, grace, first time.Duration) <-chan bool {
	done := make(chan bool, 1)
	go func() { done <- srv.WaitUntilAbandoned(context.Background(), grace, first) }()
	return done
}

func waitPages(t *testing.T, srv *Server, want int) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		srv.mu.Lock()
		pages := srv.pages
		srv.mu.Unlock()
		if pages == want {
			return
		}
	}
	t.Fatalf("pages never reached %d", want)
}

func TestAbandonedWhenNoPageEverConnects(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	select {
	case got := <-abandoned(srv, time.Hour, 50*time.Millisecond):
		if !got {
			t.Fatal("want abandoned")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("did not give up waiting for the first page")
	}
}

func TestAbandonedAfterTheLastPageCloses(t *testing.T) {
	srv, ts := newTestServer(t, nil)
	main, tutorial := open(t, ts, "/ws"), open(t, ts, "/presence")
	waitPages(t, srv, 2)
	done := abandoned(srv, 500*time.Millisecond, 50*time.Millisecond)

	main.Close(websocket.StatusNormalClosure, "")
	waitPages(t, srv, 1)
	select {
	case <-done:
		t.Fatal("the tutorial is still open")
	case <-time.After(700 * time.Millisecond):
	}

	// A reload: the page closes and opens again within the grace time.
	tutorial.Close(websocket.StatusNormalClosure, "")
	waitPages(t, srv, 0)
	again := open(t, ts, "/ws")
	waitPages(t, srv, 1)
	select {
	case <-done:
		t.Fatal("a reload must not count as closing")
	case <-time.After(700 * time.Millisecond):
	}

	again.Close(websocket.StatusNormalClosure, "")
	select {
	case got := <-done:
		if !got {
			t.Fatal("want abandoned")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("not abandoned after the last page closed")
	}
}

func TestWaitStopsWithContext(t *testing.T) {
	srv, _ := newTestServer(t, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if srv.WaitUntilAbandoned(ctx, time.Hour, time.Hour) {
		t.Fatal("cancelled context must return false")
	}
}

func TestInstanceAnswersOnlyAFingerprint(t *testing.T) {
	_, ts := newTestServer(t, nil)
	resp, err := http.Get(ts.URL + "/instance")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var got map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["app"] != "grafuria" || got["identity"] != "abc123" {
		t.Fatalf("got %v", got)
	}
}

func TestPresenceChecksTheOrigin(t *testing.T) {
	_, ts := newTestServer(t, []string{"http://127.0.0.1:1"})
	url := "ws" + strings.TrimPrefix(ts.URL, "http") + "/presence"
	opts := &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {"http://evil.example"}}}
	if conn, _, err := websocket.Dial(context.Background(), url, opts); err == nil {
		conn.CloseNow()
		t.Fatal("presence accepted another origin")
	}
}
