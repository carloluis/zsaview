package layout

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// fakeOryx answers every request with a one-layer layout of the given
// revision, or fails if it is "". The cache goes to the returned directory.
func fakeOryx(t *testing.T, revision *string) (home string) {
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("LocalAppData", home)
	http.DefaultClient.Transport = roundTrip(func(*http.Request) (*http.Response, error) {
		if *revision == "" {
			return nil, errors.New("offline")
		}
		body := fmt.Sprintf(`{"data":{"layout":{"title":"T","revision":{"hashId":%q,"layers":[{"title":"Base","keys":[]}]}}}}`, *revision)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	t.Cleanup(func() { http.DefaultClient.Transport = nil })
	return home
}

func files(t *testing.T, dir string) []string {
	var out []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, filepath.Base(p))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

func TestLoadCachesForOfflineUse(t *testing.T) {
	rev := "rev1"
	home := fakeOryx(t, &rev)
	ref := Ref{"abc", "latest"}
	if _, src, err := Load(context.Background(), ref, "voyager"); err != nil || src != "oryx" {
		t.Fatalf("online: source %q, %v", src, err)
	}
	if got, want := files(t, home), []string{"abc-latest.json", "abc-rev1.json"}; !slices.Equal(got, want) {
		t.Errorf("cached files = %q, want %q", got, want)
	}
	rev = ""
	if l, _, err := Load(context.Background(), ref, "voyager"); err != nil || l.Title != "T" {
		t.Errorf("offline: %+v, %v", l, err)
	}
	if _, _, err := Download(context.Background(), ref, "voyager"); err == nil {
		t.Error("Download must not fall back to the cache")
	}
}

func TestUnsafeRevisionIsNotCached(t *testing.T) {
	rev := "x/../../../../evil"
	home := fakeOryx(t, &rev)
	if _, _, err := Load(context.Background(), Ref{"abc", "latest"}, "voyager"); err != nil {
		t.Fatalf("the layout itself is still usable: %v", err)
	}
	if got, want := files(t, home), []string{"abc-latest.json"}; !slices.Equal(got, want) {
		t.Errorf("files written = %q, want %q", got, want)
	}
}

func TestLoadFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "layout.json")
	load := func(body string) (*Layout, error) {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return LoadFile(path)
	}
	const bare = `{"hash_id": "abc", "title": "T", "layers": [{"title": "Base", "keys": []}]}`
	for name, body := range map[string]string{
		"cache file":            bare,
		"zsaview layout output": `{"info": {"loaded": true, "title": "T"}, "layout": ` + bare + `}`,
	} {
		l, err := load(body)
		if err != nil || l.HashID != "abc" || l.Title != "T" || len(l.Layers) != 1 {
			t.Errorf("%s: got %+v, %v", name, l, err)
		}
	}
	for _, body := range []string{`{}`, `{"info": {"loaded": false}, "layout": null}`, `{"layout": {"layers": []}}`, `{`} {
		if _, err := load(body); err == nil {
			t.Errorf("%s: accepted", body)
		}
	}
}

// Macros in a layout can hold typed secrets.
func TestCacheIsPrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no Unix permissions")
	}
	rev := "rev1"
	fakeOryx(t, &rev)
	base, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(base, "zsaview")
	file := filepath.Join(dir, "abc-rev1.json")
	// Left behind by an older version.
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(context.Background(), Ref{"abc", "rev1"}, "voyager"); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]fs.FileMode{dir: 0o700, file: 0o600} {
		fi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := fi.Mode().Perm(); got != want {
			t.Errorf("%s: mode %o, want %o", path, got, want)
		}
	}
}
