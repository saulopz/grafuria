// Package server is the web server of Grafuria: the page, the tutorial,
// and one WebSocket (/ws) that speaks the protocol described in the
// session package.
//
// The server also knows how many pages are open (the main page through
// /ws, other pages such as the tutorial through /presence), so the
// program can quit when the user closes the last one, and it answers
// /instance, so a second start can find it instead of starting another.
//
// SECURITY: algorithms run code on the user's machine. The server listens on
// 127.0.0.1 only, and the WebSocket accepts only its own page (Origin
// check), so another website open in the browser cannot drive it.
package server

import (
	"context"
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/saulopz/grafuria/internal/session"
)

// FlushInterval is how often state changes are sent (~60 per second).
const FlushInterval = 16 * time.Millisecond

// Server serves one session to any number of pages.
type Server struct {
	session *session.Session
	static  fs.FS
	docs    fs.FS
	// allowedOrigins lists the page origins allowed on the WebSocket;
	// nil allows any (tests only).
	allowedOrigins []string

	// identity tells this program apart from other Grafurias (version
	// and folders); see /instance.
	identity string

	mu      sync.Mutex
	clients map[*client]bool
	// pages counts the open pages (main page and tutorial). lastPage is
	// when the count last dropped to zero; seenPage, whether any page
	// ever connected.
	pages    int
	lastPage time.Time
	seenPage bool
}

type client struct {
	conn *websocket.Conn
	send chan session.Message
}

// New creates the server. Call Run to start sending updates.
func New(s *session.Session, static, docs fs.FS, allowedOrigins []string) *Server {
	return &Server{session: s, static: static, docs: docs,
		allowedOrigins: allowedOrigins, clients: map[*client]bool{}}
}

// SetIdentity sets what /instance answers (see Identity in main).
func (srv *Server) SetIdentity(id string) { srv.identity = id }

// pageOpened and pageClosed keep the count of open pages.
func (srv *Server) pageOpened() {
	srv.mu.Lock()
	srv.pages++
	srv.seenPage = true
	srv.mu.Unlock()
}

func (srv *Server) pageClosed() {
	srv.mu.Lock()
	srv.pages--
	if srv.pages == 0 {
		srv.lastPage = time.Now()
	}
	srv.mu.Unlock()
}

// WaitUntilAbandoned returns true when the program is no longer used:
// every page has been closed for grace (a reload reconnects well within
// it), or no page connected within firstPage after the call. It returns
// false if ctx ends first.
func (srv *Server) WaitUntilAbandoned(ctx context.Context, grace, firstPage time.Duration) bool {
	start := time.Now()
	ticker := time.NewTicker(min(grace, firstPage) / 10)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
		}
		srv.mu.Lock()
		pages, seen, last := srv.pages, srv.seenPage, srv.lastPage
		srv.mu.Unlock()
		switch {
		case pages > 0:
		case !seen && time.Since(start) >= firstPage:
			return true
		case seen && time.Since(last) >= grace:
			return true
		}
	}
}

// Handler returns the HTTP routes.
func (srv *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	page := func(name string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			http.ServeFileFS(w, r, srv.static, name)
		}
	}
	mux.HandleFunc("GET /{$}", page("index.html"))
	mux.HandleFunc("GET /tutorial", page("tutorial.html"))
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(srv.static)))
	mux.Handle("GET /docs/", http.StripPrefix("/docs/", http.FileServerFS(srv.docs)))
	mux.HandleFunc("/ws", srv.websocket)
	mux.HandleFunc("/presence", srv.presence)
	mux.HandleFunc("GET /instance", srv.instance)
	return mux
}

// Run sends batched updates to every page until ctx is cancelled.
func (srv *Server) Run(ctx context.Context) {
	ticker := time.NewTicker(FlushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			srv.mu.Lock()
			hasClients := len(srv.clients) > 0
			srv.mu.Unlock()
			if hasClients {
				srv.broadcast(srv.session.TakeUpdates())
			}
		}
	}
}

func (srv *Server) broadcast(messages []session.Message) {
	srv.mu.Lock()
	defer srv.mu.Unlock()
	for _, m := range messages {
		for c := range srv.clients {
			select {
			case c.send <- m:
			default: // a page that does not keep up is dropped
				srv.drop(c)
			}
		}
	}
}

// drop removes a client; srv.mu must be held.
func (srv *Server) drop(c *client) {
	if srv.clients[c] {
		delete(srv.clients, c)
		close(c.send)
	}
}

func (srv *Server) originAllowed(origin string) bool {
	if srv.allowedOrigins == nil {
		return true
	}
	for _, allowed := range srv.allowedOrigins {
		if origin == allowed {
			return true
		}
	}
	return false
}

func (srv *Server) websocket(w http.ResponseWriter, r *http.Request) {
	if !srv.originAllowed(r.Header.Get("Origin")) {
		http.Error(w, "origin not allowed", http.StatusForbidden)
		return
	}
	// Origin was checked above.
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	srv.pageOpened()
	defer srv.pageClosed()
	c := &client{conn: conn, send: make(chan session.Message, 4096)}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	// The greeting goes first, before this page receives broadcasts.
	srv.mu.Lock()
	for _, m := range srv.session.Greeting() {
		c.send <- m
	}
	srv.clients[c] = true
	srv.mu.Unlock()

	go srv.writer(ctx, c, cancel)
	defer func() {
		srv.mu.Lock()
		srv.drop(c)
		srv.mu.Unlock()
		conn.CloseNow()
	}()

	for {
		var command session.Message
		if err := wsjson.Read(ctx, conn, &command); err != nil {
			return
		}
		srv.broadcast(srv.session.Handle(command))
	}
}

func (srv *Server) writer(ctx context.Context, c *client, cancel context.CancelFunc) {
	defer cancel()
	for m := range c.send {
		writeCtx, done := context.WithTimeout(ctx, 10*time.Second)
		err := wsjson.Write(writeCtx, c.conn, m)
		done()
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("websocket write: %v", err)
			}
			return
		}
	}
}

// presence is a WebSocket that only says "this page is open": the
// tutorial uses it, so reading it with the main page closed does not make
// Grafuria quit.
func (srv *Server) presence(w http.ResponseWriter, r *http.Request) {
	if !srv.originAllowed(r.Header.Get("Origin")) {
		http.Error(w, "origin not allowed", http.StatusForbidden)
		return
	}
	// Origin was checked above.
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	defer conn.CloseNow()
	srv.pageOpened()
	defer srv.pageClosed()
	for {
		if _, _, err := conn.Read(r.Context()); err != nil {
			return
		}
	}
}

// instance answers who this is, so a second start can reuse it. Only a
// fingerprint: no folder names leave the program.
func (srv *Server) instance(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"app": "grafuria", "identity": srv.identity})
}
