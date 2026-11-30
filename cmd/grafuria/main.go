// Command grafuria starts the Grafuria web interface, or runs algorithms
// without interface for experiments.
//
//	grafuria [--web] [--no-browser] [--quit-when-closed[=false]] [--port=N] [--graphs=DIR] [--algorithms=DIR]
//	grafuria --headless graph=PATH algorithm=DIR [runs=N] [seed=S] [workers=N] ...
//	grafuria --version
//
// Grafuria works from the folder that holds graphs/ and algorithms/. If
// the current folder has no
// graphs/, it uses the folder of the executable, so a double click also
// works. The first line printed has the address: "http://127.0.0.1:PORT/".
//
// When it opens the browser itself (a double click), Grafuria quits a few
// seconds after its last page is closed, and a second start opens the
// browser on the Grafuria already running instead of starting another.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/saulopz/grafuria"
	"github.com/saulopz/grafuria/internal/headless"
	"github.com/saulopz/grafuria/internal/server"
	"github.com/saulopz/grafuria/internal/session"
)

// version is set when building a release: -ldflags "-X main.version=v3.0.0".
var version = "dev"

// Ports tried, in order, when --port is not given.
const firstPort, lastPort = 8765, 8814

// When Grafuria opened the browser, it quits once every page has been
// closed for quitGrace (a reload reconnects well within it), or if no page
// connects within firstPageWait.
var (
	quitGrace     = 10 * time.Second
	firstPageWait = 2 * time.Minute
)

func main() {
	args := os.Args[1:]
	for i, arg := range args {
		switch arg {
		case "--version":
			fmt.Println("grafuria", version)
			return
		case "--headless":
			rest := append(append([]string{}, args[:i]...), args[i+1:]...)
			rest = absolutePaths(rest) // before moving to the project folder
			moveToProjectFolder()
			os.Exit(headless.Main(rest, os.Stdout, os.Stderr))
		}
	}
	moveToProjectFolder()
	if err := run(args); err != nil {
		fmt.Fprintln(os.Stderr, "grafuria:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("grafuria", flag.ContinueOnError)
	web := flags.Bool("web", false, "start the web interface (the default)")
	noBrowser := flags.Bool("no-browser", false, "do not open the browser")
	quitFlag := flags.Bool("quit-when-closed", false,
		"quit a few seconds after the last page is closed (default: yes when Grafuria opens the browser)")
	port := flags.Int("port", 0, "port (default: first free from 8765)")
	graphs := flags.String("graphs", "graphs", "folder of graph files")
	algorithms := flags.String("algorithms", "algorithms", "folder of algorithms")
	if err := flags.Parse(args); err != nil {
		return err
	}
	_ = *web // the web interface is the only one for now
	identity := Identity(*graphs, *algorithms)
	// By default Grafuria quits with its last page only when it opened the
	// browser itself (a double click): with --no-browser someone is using
	// it from a terminal. --quit-when-closed[=false] decides explicitly.
	quitWhenClosed := !*noBrowser
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "quit-when-closed" {
			quitWhenClosed = *quitFlag
		}
	})

	if *port == 0 && !*noBrowser {
		if url := findRunning(identity, firstPort, lastPort); url != "" {
			fmt.Printf("Grafuria %s is already running: %s\n", version, url)
			openBrowser(url)
			return nil
		}
	}

	listener, err := listen(*port)
	if err != nil {
		return err
	}
	addr := listener.Addr().(*net.TCPAddr)
	url := fmt.Sprintf("http://127.0.0.1:%d/", addr.Port)
	origins := []string{
		fmt.Sprintf("http://127.0.0.1:%d", addr.Port),
		fmt.Sprintf("http://localhost:%d", addr.Port),
	}

	sess := session.New(*graphs, *algorithms)
	defer sess.Close()
	srv := server.New(sess, grafuria.Static(), grafuria.Docs(), origins)
	srv.SetIdentity(identity)
	httpServer := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go srv.Run(ctx)
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdown)
	}()

	if quitWhenClosed {
		go func() {
			if srv.WaitUntilAbandoned(ctx, quitGrace, firstPageWait) {
				fmt.Println("No Grafuria page is open: quitting.")
				stop()
			}
		}()
		fmt.Printf("Grafuria %s: %s  (quits when its last page is closed, or with Ctrl+C)\n", version, url)
	} else {
		fmt.Printf("Grafuria %s: %s  (Ctrl+C to quit)\n", version, url)
	}
	if !*noBrowser {
		go func() {
			time.Sleep(500 * time.Millisecond)
			openBrowser(url)
		}()
	}
	if err := httpServer.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// listen opens 127.0.0.1:port, or the first free port from firstPort.
func listen(port int) (net.Listener, error) {
	if port != 0 {
		return net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	}
	for p := firstPort; p <= lastPort; p++ {
		if l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p)); err == nil {
			return l, nil
		}
	}
	return nil, fmt.Errorf("no free port between %d and %d", firstPort, lastPort)
}

// Identity is a fingerprint of this version working on these folders. Two
// starts with the same identity are the same Grafuria: the second one
// reuses the first. A different version or other folders start their own.
func Identity(graphs, algorithms string) string {
	g, _ := filepath.Abs(graphs)
	a, _ := filepath.Abs(algorithms)
	sum := sha256.Sum256([]byte(version + "\n" + g + "\n" + a))
	return hex.EncodeToString(sum[:8])
}

// findRunning returns the address of a Grafuria with this identity on one
// of the ports, or "" if there is none.
func findRunning(identity string, from, to int) string {
	client := &http.Client{Timeout: 300 * time.Millisecond}
	for p := from; p <= to; p++ {
		url := fmt.Sprintf("http://127.0.0.1:%d/", p)
		resp, err := client.Get(url + "instance")
		if err != nil {
			continue
		}
		var answer struct{ App, Identity string }
		err = json.NewDecoder(io.LimitReader(resp.Body, 1024)).Decode(&answer)
		resp.Body.Close()
		if err == nil && answer.App == "grafuria" && answer.Identity == identity {
			return url
		}
	}
	return ""
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

// moveToProjectFolder changes to the folder of the executable when the
// current folder has no graphs/ but that one has (e.g. after a double
// click, which may start the program in the user's home folder).
func moveToProjectFolder() {
	if isDir("graphs") {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return
	}
	dir := filepath.Dir(exe)
	if isDir(filepath.Join(dir, "graphs")) {
		_ = os.Chdir(dir)
	}
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// absolutePaths makes graph= and algorithm= absolute, so they keep pointing
// to the same files if the program changes folder.
func absolutePaths(args []string) []string {
	out := make([]string, len(args))
	for i, arg := range args {
		key, value, ok := strings.Cut(arg, "=")
		if ok && (key == "graph" || key == "algorithm") && value != "" {
			if abs, err := filepath.Abs(value); err == nil {
				arg = key + "=" + abs
			}
		}
		out[i] = arg
	}
	return out
}
