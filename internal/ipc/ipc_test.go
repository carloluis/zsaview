package ipc

import (
	"encoding/json"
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
