package ipc

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"zsaview/internal/device"
	"zsaview/internal/keyboard"
	"zsaview/internal/state"
)

func TestServerRoundTrip(t *testing.T) {
	store := state.New(keyboard.Voyager)
	srv := &Server{Store: store, Ctl: device.NewSim(store, "abc/def")}
	sock := filepath.Join(t.TempDir(), "z.sock")
	if err := srv.Listen(sock); err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	if err := (&Server{Store: store}).Listen(sock); err == nil {
		t.Fatal("second server must not steal a live socket")
	}

	events := make(chan string, 8)
	go Watch(sock, func(line []byte) bool {
		var e state.Event
		_ = json.Unmarshal(line, &e)
		events <- e.Type
		return true
	})
	time.Sleep(100 * time.Millisecond) // let the watcher subscribe

	two := 2
	if _, err := Call(sock, Request{Cmd: "set-layer", Layer: &two}); err != nil {
		t.Fatal(err)
	}
	raw, err := Call(sock, Request{Cmd: "layer"})
	if err != nil {
		t.Fatal(err)
	}
	var li state.LayerInfo
	_ = json.Unmarshal(raw, &li)
	if li.Index != 2 {
		t.Errorf("layer = %d, want 2", li.Index)
	}
	select {
	case typ := <-events:
		if typ != "layer" {
			t.Errorf("watch event = %q", typ)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no watch event")
	}

	if _, err := Call(sock, Request{Cmd: "nope"}); err == nil {
		t.Error("unknown command should fail")
	}
}

func TestLayerRange(t *testing.T) {
	store := state.New(keyboard.Voyager)
	srv := &Server{Store: store, Ctl: device.NewSim(store, "abc/def")}
	ptr := func(n int) *int { return &n }

	for _, req := range []Request{
		{Cmd: "keys", Layer: ptr(state.MaxLayer + 1)},
		{Cmd: "set-layer", Layer: ptr(256)},
		{Cmd: "set-layer", Layer: ptr(-1)},
		{Cmd: "inject", Kind: "layer", Layer: ptr(-1)},
		{Cmd: "inject", Kind: "layer", Key: -1},
	} {
		if _, err := srv.dispatch(req); err == nil {
			t.Errorf("%+v: out-of-range layer accepted", req)
		}
	}
	if n := store.Layer().Index; n != 0 {
		t.Errorf("rejected requests moved the layer to %d", n)
	}

	for _, req := range []Request{
		{Cmd: "keys"},
		{Cmd: "set-layer", Layer: ptr(state.MaxLayer)},
		{Cmd: "inject", Kind: "layer", Layer: ptr(0)},
		{Cmd: "inject", Kind: "keyup", Key: 51}, // a key index, not a layer
	} {
		if _, err := srv.dispatch(req); err != nil {
			t.Errorf("%+v: %v", req, err)
		}
	}
}

func TestListenOnlyReplacesSockets(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(file, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := &Server{Store: state.New(keyboard.Voyager)}
	if err := srv.Listen(file); err == nil {
		srv.Close()
		t.Error("Listen should refuse a path that is not a socket")
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != "keep me" {
		t.Errorf("file was touched: %q, %v", b, err)
	}

	// A crashed instance leaves its socket behind; that one must be replaced.
	stale := filepath.Join(dir, "z.sock")
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: stale, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	ln.SetUnlinkOnClose(false)
	_ = ln.Close()
	if err := srv.Listen(stale); err != nil {
		t.Fatalf("stale socket not replaced: %v", err)
	}
	srv.Close()
}

func TestPrivateCommand(t *testing.T) {
	store := state.New(keyboard.Voyager)
	srv := &Server{Store: store, Ctl: device.NewSim(store, "abc/def")}
	for _, step := range []struct {
		kind string
		want bool
	}{{"on", true}, {"on", true}, {"toggle", false}, {"toggle", true}, {"off", false}} {
		if _, err := srv.dispatch(Request{Cmd: "private", Kind: step.kind}); err != nil {
			t.Fatal(err)
		}
		if got := store.Snapshot().Private; got != step.want {
			t.Fatalf("after %q: private = %v", step.kind, got)
		}
	}
	if _, err := srv.dispatch(Request{Cmd: "private", Kind: "onn"}); err == nil {
		t.Error("a typo must not look like success")
	}
}
