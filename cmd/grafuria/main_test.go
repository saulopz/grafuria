package main

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestIdentityDependsOnVersionAndFolders(t *testing.T) {
	a := Identity("graphs", "algorithms")
	if a != Identity("./graphs", "algorithms/") {
		t.Error("the same folders, written another way, must match")
	}
	if a == Identity("other", "algorithms") {
		t.Error("other folders must not match")
	}
	old := version
	version = "v0.0.1"
	defer func() { version = old }()
	if a == Identity("graphs", "algorithms") {
		t.Error("another version must not match")
	}
}

// startGrafuria runs the program as with a double click (it quits when
// abandoned), without opening a browser, and returns its address and a
// channel closed when run returns.
func startGrafuria(t *testing.T, args ...string) (string, <-chan error) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- run(args) }()
	identity := Identity("../../graphs", "../../algorithms")
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if url := findRunning(identity, firstPort, lastPort); url != "" {
			return url, done
		}
	}
	t.Fatal("Grafuria did not start")
	return "", nil
}

func TestQuitsWhenTheLastPageCloses(t *testing.T) {
	oldGrace, oldFirst := quitGrace, firstPageWait
	quitGrace, firstPageWait = 300*time.Millisecond, time.Minute
	defer func() { quitGrace, firstPageWait = oldGrace, oldFirst }()

	// --no-browser keeps CI from opening one; --quit-when-closed is the
	// behaviour of a double click.
	url, done := startGrafuria(t, "--no-browser", "--quit-when-closed",
		"--graphs=../../graphs", "--algorithms=../../algorithms")

	ws := "ws" + strings.TrimPrefix(url, "http") + "ws"
	opts := &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {strings.TrimSuffix(url, "/")}}}
	conn, _, err := websocket.Dial(context.Background(), ws, opts)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		t.Fatalf("quit with a page open: %v", err)
	case <-time.After(600 * time.Millisecond):
	}
	conn.Close(websocket.StatusNormalClosure, "")
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("still running after the last page closed")
	}
	if findRunning(Identity("../../graphs", "../../algorithms"), firstPort, lastPort) != "" {
		t.Fatal("the address still answers")
	}
}

func TestFindRunningIgnoresOtherPrograms(t *testing.T) {
	l, err := listen(0)
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(interface{ String() string }).String()
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"app": "something else", "identity": "x"}`)
	})}
	go srv.Serve(l)
	defer srv.Close()
	if url := findRunning("x", firstPort, lastPort); url != "" {
		t.Fatalf("%s answered as Grafuria (%s)", url, port)
	}
}
