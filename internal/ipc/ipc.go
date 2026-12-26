// Package ipc exposes the store over a Unix socket using newline-delimited
// JSON, so the running app can be queried from a shell.
package ipc

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"

	"zsaview/internal/device"
	"zsaview/internal/state"
)

type Request struct {
	Cmd   string `json:"cmd"`
	Layer *int   `json:"layer,omitempty"`
	Kind  string `json:"kind,omitempty"`
	Key   int    `json:"key,omitempty"`
	Arg   string `json:"arg,omitempty"`
}

type Response struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
	Data  any    `json:"data,omitempty"`
}

// Commands handled by the server; "watch" streams events instead of replying once.
var Commands = []string{"status", "device", "layer", "layers", "keys", "layout", "pressed",
	"watch", "set-layer", "reload", "private", "heatmap", "inject", "ui"}

// DefaultSocket is $ZSAVIEW_SOCKET, or else a path in a folder that belongs to
// the user. In the shared /tmp, another user could take the path first.
func DefaultSocket() string {
	const name = "zsaview.sock"
	if p := os.Getenv("ZSAVIEW_SOCKET"); p != "" {
		return p
	}
	for _, env := range []string{"TMPDIR", "XDG_RUNTIME_DIR"} {
		if dir := os.Getenv(env); dir != "" {
			return filepath.Join(dir, name)
		}
	}
	if dir := cacheDir(); dir != "" && runtime.GOOS != "windows" {
		return filepath.Join(dir, name)
	}
	return filepath.Join(os.TempDir(), name) // per user on Windows
}

// cacheDir is zsaview's cache folder, or "" if there is no home folder.
func cacheDir() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "zsaview")
}

var chmod = os.Chmod // replaced in tests

type Server struct {
	Store  *state.Store
	Ctl    device.Controller
	Reload func() error
	ln     net.Listener
	ui     atomic.Pointer[func(action, arg string) error]
}

// SetUI registers the handler for window actions (show, hide, toggle, theme, quit).
func (s *Server) SetUI(fn func(action, arg string) error) { s.ui.Store(&fn) }

// Listen binds the socket, refusing to steal it from a live instance.
func (s *Server) Listen(path string) error {
	if c, err := net.DialTimeout("unix", path, 300*time.Millisecond); err == nil {
		c.Close()
		return fmt.Errorf("another zsaview is already serving %s", path)
	}
	// Only a stale socket may be replaced; anything else is a mistyped path.
	if fi, err := os.Lstat(path); err == nil {
		if fi.Mode()&os.ModeSocket == 0 {
			return fmt.Errorf("socket path %s exists and is not a socket", path)
		}
		_ = os.Remove(path)
	}
	// Other folders are not created: the path may be mistyped.
	if dir := filepath.Dir(path); dir == cacheDir() {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	if err := chmod(path, 0o600); err != nil && runtime.GOOS != "windows" {
		_ = ln.Close() // also removes the socket
		return fmt.Errorf("cannot restrict the socket to your user: %w", err)
	}
	s.ln = ln
	go s.serve()
	return nil
}

func (s *Server) Close() {
	if s.ln != nil {
		path := s.ln.Addr().String()
		s.ln.Close()
		_ = os.Remove(path)
	}
}

func (s *Server) serve() {
	for {
		c, err := s.ln.Accept()
		if err != nil {
			return
		}
		go s.handle(c)
	}
}

func (s *Server) handle(c net.Conn) {
	defer c.Close()
	sc := bufio.NewScanner(c)
	enc := json.NewEncoder(c)
	for sc.Scan() {
		var req Request
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
			_ = enc.Encode(Response{Error: "bad request: " + err.Error()})
			continue
		}
		if req.Cmd == "watch" {
			s.watch(c, enc)
			return
		}
		data, err := s.dispatch(req)
		resp := Response{OK: err == nil, Data: data}
		if err != nil {
			resp.Error = err.Error()
		}
		if enc.Encode(resp) != nil {
			return
		}
	}
}

func (s *Server) watch(c net.Conn, enc *json.Encoder) {
	ch, cancel := s.Store.Subscribe()
	defer cancel()
	closed := make(chan struct{})
	go func() { // detect client hang-up
		_, _ = c.Read(make([]byte, 1))
		close(closed)
	}()
	for {
		select {
		case e, ok := <-ch:
			if !ok || enc.Encode(e) != nil {
				return
			}
		case <-closed:
			return
		}
	}
}

func checkLayer(n int) error {
	if n < 0 || n > state.MaxLayer {
		return fmt.Errorf("layer %d out of range (0-%d)", n, state.MaxLayer)
	}
	return nil
}

func (s *Server) dispatch(req Request) (any, error) {
	layer := -1
	if req.Layer != nil {
		layer = *req.Layer
		if err := checkLayer(layer); err != nil {
			return nil, err
		}
	}
	switch req.Cmd {
	case "status":
		return s.Store.Snapshot(), nil
	case "device":
		return s.Store.Device(), nil
	case "layer":
		return s.Store.Layer(), nil
	case "layers":
		return s.Store.Layers(), nil
	case "pressed":
		return s.Store.Pressed(), nil
	case "keys":
		n, keys := s.Store.Keys(layer)
		return map[string]any{"layer": n, "keys": keys}, nil
	case "layout":
		l, info := s.Store.Layout()
		return map[string]any{"info": info, "layout": l}, nil
	case "set-layer":
		if req.Layer == nil {
			return nil, errors.New("layer required")
		}
		return nil, s.Ctl.SetLayer(*req.Layer)
	case "reload":
		if s.Reload == nil {
			return nil, errors.New("reload not supported")
		}
		return nil, s.Reload()
	case "heatmap":
		id, all, keys := s.Store.Totals()
		return map[string]any{"layout": id, "presses": all, "keys": keys}, nil
	case "private":
		on := req.Kind == "on"
		switch req.Kind {
		case "on", "off":
		case "toggle":
			on = !s.Store.Snapshot().Private
		default:
			return nil, fmt.Errorf("private: want on, off or toggle, got %q", req.Kind)
		}
		s.Store.SetPrivate(on)
		return map[string]bool{"private": on}, nil
	case "inject":
		a := req.Key
		if req.Layer != nil {
			a = *req.Layer
		}
		if req.Kind == "layer" {
			if err := checkLayer(a); err != nil {
				return nil, err
			}
		}
		return nil, s.Ctl.Inject(req.Kind, a, 0)
	case "ui":
		fn := s.ui.Load()
		if fn == nil {
			return nil, errors.New("no window (running --headless)")
		}
		return nil, (*fn)(req.Kind, req.Arg)
	}
	return nil, fmt.Errorf("unknown command %q", req.Cmd)
}

// Call sends one request and returns the raw JSON data of the response.
func Call(socket string, req Request) (json.RawMessage, error) {
	c, err := net.DialTimeout("unix", socket, time.Second)
	if err != nil {
		return nil, fmt.Errorf("zsaview is not running (socket %s): %w", socket, err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(20 * time.Second))
	if err := json.NewEncoder(c).Encode(req); err != nil {
		return nil, err
	}
	var resp struct {
		OK    bool            `json:"ok"`
		Error string          `json:"error"`
		Data  json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(c).Decode(&resp); err != nil {
		return nil, err
	}
	if !resp.OK {
		return nil, errors.New(resp.Error)
	}
	return resp.Data, nil
}

// Watch streams events (raw JSON lines) to fn until it returns false or the
// connection drops.
func Watch(socket string, fn func(line []byte) bool) error {
	c, err := net.DialTimeout("unix", socket, time.Second)
	if err != nil {
		return fmt.Errorf("zsaview is not running (socket %s): %w", socket, err)
	}
	defer c.Close()
	if err := json.NewEncoder(c).Encode(Request{Cmd: "watch"}); err != nil {
		return err
	}
	sc := bufio.NewScanner(c)
	for sc.Scan() {
		if !fn(sc.Bytes()) {
			return nil
		}
	}
	return sc.Err()
}
