package heatmap

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"zsaview/internal/keyboard"
	"zsaview/internal/state"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}

func newStore() *state.Store {
	s := state.New(keyboard.Voyager)
	s.UpdateDevice(func(d *state.Device) { d.Connected, d.Paired, d.Firmware = true, true, "abc/rev1" })
	return s
}

// press presses the first key n times.
func press(s *state.Store, n int) {
	for range n {
		s.Key(0, 1, true)
		s.Key(0, 1, false)
	}
}

func total(s *state.Store) int {
	_, keys := s.Keys(0)
	return keys[0].Total
}

func saved(path string) int {
	c, _ := Load(path)
	return c["abc"][time.Now().Format("2006-01")][0][0]
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("timed out: " + what)
		}
	}
}

func TestRecordAcrossRestartsAndMachines(t *testing.T) {
	dir := t.TempDir()
	mine, old := filepath.Join(dir, "new", "mine.json"), filepath.Join(dir, "old.json")
	oldBody := `{"zsaview_heatmap":1,"layouts":{"abc":{"2020-01":{"0":{"0":100}},"2020-02":{"0":{"0":5}}},"other":{"2020-01":{"0":{"0":7}}}}}`
	write(t, old, oldBody)

	for run := 1; run <= 2; run++ {
		s := newStore()
		ctx, stop := context.WithCancel(context.Background())
		done := start(ctx, s, []string{mine, old, old}, true, time.Hour)
		press(s, 2)
		s.SetPrivate(true)
		press(s, 50)
		s.SetPrivate(false)
		eventually(t, "both files added up", func() bool { return total(s) == 105+2*run })
		stop()
		<-done
	}
	if n := saved(mine); n != 4 {
		t.Errorf("saved %d presses, want 4: %s", n, read(t, mine))
	}
	if got := read(t, old); got != oldBody {
		t.Errorf("only the first file may be written, but the other is now %s", got)
	}
}

func TestUnreadableFileIsNeverReplaced(t *testing.T) {
	for name, body := range map[string]string{
		"damaged":       `{"zsaview_heatmap":1,"layouts":{"abc"`,
		"newer version": `{"zsaview_heatmap":2}`,
		"another file":  `{"overlay": true}`,
	} {
		path := filepath.Join(t.TempDir(), "mine.json")
		write(t, path, body)
		s := newStore()
		ctx, stop := context.WithCancel(context.Background())
		done := start(ctx, s, []string{path}, true, time.Millisecond)
		press(s, 3)
		eventually(t, name+": error shown", func() bool { return s.Snapshot().Heatmap.Error != "" })
		time.Sleep(20 * time.Millisecond) // several save attempts
		if got := read(t, path); got != body {
			t.Fatalf("%s: file replaced with %s", name, got)
		}

		// Once the file is repaired, nothing recorded meanwhile is lost.
		write(t, path, "")
		eventually(t, name+": saved after repair", func() bool { return saved(path) == 3 })
		stop()
		<-done
	}
}

func TestDisabledOnlyReads(t *testing.T) {
	dir := t.TempDir()
	mine, missing := filepath.Join(dir, "mine.json"), filepath.Join(dir, "missing.json")
	s := newStore()
	<-start(context.Background(), s, []string{mine, missing}, false, time.Millisecond)
	press(s, 1)
	eventually(t, "missing extra file reported", func() bool {
		return strings.Contains(s.Snapshot().Heatmap.Error, "missing.json")
	})
	if _, err := os.Stat(mine); !os.IsNotExist(err) {
		t.Errorf("file written although recording is off: %v", err)
	}
	if h := s.Snapshot().Heatmap; h.Recording || strings.Contains(h.Error, "mine.json") {
		t.Errorf("heatmap = %+v", h)
	}
}

func TestSaveFollowsSymlink(t *testing.T) {
	dir := t.TempDir()
	target, link := filepath.Join(dir, "target.json"), filepath.Join(dir, "link.json")
	write(t, target, "")
	if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}
	c := Counts{}
	c.add("abc", "2020-01", 0, 1, 2)
	if err := Add(link, c); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("symlink replaced by a file: %v", err)
	}
	if got, err := Load(target); err != nil || got["abc"]["2020-01"][0][1] != 2 {
		t.Errorf("target = %v, %v", got, err)
	}
}
