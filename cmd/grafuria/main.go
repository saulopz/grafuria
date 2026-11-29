// Command grafuria starts the Grafuria web interface, or runs scripts
// without interface for experiments.
//
//	grafuria --web [--no-browser] [--port=N] [--graphs=DIR] [--scripts=DIR]
//	grafuria --headless graph=PATH script=PATH [runs=N] [seed=S] [workers=N] ...
//
// Run it from the folder that holds graphs/ and scripts/ (Lua scripts use
// dofile("scripts/...")). The first line printed is the address:
// "Grafuria web: http://127.0.0.1:PORT/".
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/saulopz/grafuria"
	"github.com/saulopz/grafuria/internal/headless"
	"github.com/saulopz/grafuria/internal/server"
	"github.com/saulopz/grafuria/internal/session"
)

func main() {
	args := os.Args[1:]
	for i, arg := range args {
		if arg == "--headless" {
			rest := append(append([]string{}, args[:i]...), args[i+1:]...)
			os.Exit(headless.Main(rest, os.Stdout, os.Stderr))
		}
	}
	if err := run(args); err != nil {
		fmt.Fprintln(os.Stderr, "grafuria:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("grafuria", flag.ContinueOnError)
	web := flags.Bool("web", false, "start the web interface (the default)")
	noBrowser := flags.Bool("no-browser", false, "do not open the browser")
	port := flags.Int("port", 0, "port (default: first free from 8765)")
	graphs := flags.String("graphs", "graphs", "folder of graph files")
	scripts := flags.String("scripts", "scripts", "folder of scripts")
	if err := flags.Parse(args); err != nil {
		return err
	}
	_ = *web // the web interface is the only one for now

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

	sess := session.New(*graphs, *scripts)
	defer sess.Close()
	srv := server.New(sess, grafuria.Static(), grafuria.Docs(), origins)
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

	fmt.Printf("Grafuria web: %s  (Ctrl+C to quit)\n", url)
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

// listen opens 127.0.0.1:port, or the first free port from 8765.
func listen(port int) (net.Listener, error) {
	if port != 0 {
		return net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	}
	for p := 8765; p < 8815; p++ {
		if l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p)); err == nil {
			return l, nil
		}
	}
	return nil, errors.New("no free port between 8765 and 8814")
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
