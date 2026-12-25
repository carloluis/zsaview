package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"zsaview/internal/keyboard"
	"zsaview/internal/layout"
	"zsaview/internal/state"
)

var (
	refA       = layout.Ref{HashID: "a", Revision: "1"}
	refB       = layout.Ref{HashID: "b", Revision: "1"}
	errOffline = errors.New("offline")
)

func ok(_ context.Context, ref layout.Ref, _ string) (*layout.Layout, string, error) {
	return &layout.Layout{HashID: ref.HashID}, "test", nil
}

func offline(context.Context, layout.Ref, string) (*layout.Layout, string, error) {
	return nil, "", errOffline
}

func newTestApp(t *testing.T, fetch, download fetchFunc) *App {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return &App{Store: state.New(keyboard.Voyager), ctx: ctx, cancel: cancel,
		fetch: fetch, download: download, retryMin: time.Millisecond}
}

func result(t *testing.T, c <-chan error) error {
	t.Helper()
	select {
	case err := <-c:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("load did not finish")
		return nil
	}
}

func TestReloadReportsFailureAndKeepsLayout(t *testing.T) {
	a := newTestApp(t, ok, offline)
	if err := a.Reload(); err == nil {
		t.Error("reload without a layout should fail")
	}
	if err := result(t, a.load(refA, false)); err != nil {
		t.Fatal(err)
	}
	if err := a.Reload(); !errors.Is(err, errOffline) {
		t.Errorf("reload error = %v, want %v", err, errOffline)
	}
	if _, info := a.Store.Layout(); info.HashID != "a" || info.Error != "" {
		t.Errorf("a failed reload should leave the layout alone: %+v", info)
	}
	a.download = ok
	if err := a.Reload(); err != nil {
		t.Errorf("reload: %v", err)
	}
}

func TestFailedLoadIsRetried(t *testing.T) {
	online := make(chan struct{})
	a := newTestApp(t, func(ctx context.Context, ref layout.Ref, g string) (*layout.Layout, string, error) {
		select {
		case <-online:
			return ok(ctx, ref, g)
		default:
			return offline(ctx, ref, g)
		}
	}, offline)
	events, unsub := a.Store.Subscribe()
	defer unsub()

	if err := result(t, a.load(refA, false)); !errors.Is(err, errOffline) {
		t.Fatalf("first attempt = %v", err)
	}
	if _, info := a.Store.Layout(); info.Error == "" {
		t.Error("the error should be visible while retrying")
	}
	// A failed reload replaces the pending retry, so it must keep retrying too.
	if err := a.Reload(); !errors.Is(err, errOffline) {
		t.Fatalf("reload = %v", err)
	}
	close(online)
	timeout := time.After(5 * time.Second)
	for {
		if _, info := a.Store.Layout(); info.Loaded {
			if info.Error != "" {
				t.Errorf("error not cleared: %q", info.Error)
			}
			return
		}
		select {
		case <-events:
		case <-timeout:
			t.Fatal("layout was never retried")
		}
	}
}

func TestNewerLoadWins(t *testing.T) {
	release := make(chan struct{})
	a := newTestApp(t, func(ctx context.Context, ref layout.Ref, g string) (*layout.Layout, string, error) {
		if ref == refA {
			<-release // slow, and finishes despite being cancelled
		}
		return ok(ctx, ref, g)
	}, ok)
	slow := a.load(refA, false)
	if err := result(t, a.load(refB, false)); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := result(t, slow); err != errSuperseded {
		t.Errorf("older load = %v, want %v", err, errSuperseded)
	}
	if _, info := a.Store.Layout(); info.HashID != "b" {
		t.Errorf("layout = %q, the older load replaced the newer one", info.HashID)
	}
}

func TestSimulatedPressesAreNotRecorded(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "heatmap.json")
	a, err := Start(Options{Sim: true, Firmware: "x y", Socket: filepath.Join(dir, "s"),
		Heatmap: []string{file}, HeatmapRecord: true, LayoutFile: writeLayout(t, dir)})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Ctl.Inject("tap", 3, 0); err != nil {
		t.Fatal(err)
	}
	a.Close()
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("heatmap file written with --sim: %v", err)
	}
	if a.Store.Snapshot().Heatmap.Recording {
		t.Error("status says it is recording")
	}
}

func writeLayout(t *testing.T, dir string) string {
	path := filepath.Join(dir, "layout.json")
	if err := os.WriteFile(path, []byte(`{"layers":[{"title":"Base","keys":[]}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
