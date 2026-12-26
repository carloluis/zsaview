// Package layout fetches Oryx layouts and renders key actions as labels.
package layout

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const Endpoint = "https://oryx.zsa.io/graphql"

// Action is one key behavior (tap, hold, ...). Oryx key JSON is loosely typed,
// so every field is optional.
type Action struct {
	Code      string          `json:"code"`
	Layer     *int            `json:"layer,omitempty"`
	Modifier  string          `json:"modifier,omitempty"`
	Modifiers *Modifiers      `json:"modifiers,omitempty"`
	Macro     json.RawMessage `json:"macro,omitempty"`
}

type Modifiers struct {
	LeftCtrl   bool `json:"leftCtrl"`
	LeftShift  bool `json:"leftShift"`
	LeftAlt    bool `json:"leftAlt"`
	LeftGui    bool `json:"leftGui"`
	RightCtrl  bool `json:"rightCtrl"`
	RightShift bool `json:"rightShift"`
	RightAlt   bool `json:"rightAlt"`
	RightGui   bool `json:"rightGui"`
}

type Key struct {
	Tap         *Action `json:"tap,omitempty"`
	Hold        *Action `json:"hold,omitempty"`
	DoubleTap   *Action `json:"doubleTap,omitempty"`
	TapHold     *Action `json:"tapHold,omitempty"`
	CustomLabel string  `json:"customLabel,omitempty"`
	GlowColor   string  `json:"glowColor,omitempty"`
}

type Layer struct {
	Title    string `json:"title"`
	Position int    `json:"position"`
	Color    string `json:"color,omitempty"`
	Keys     []Key  `json:"keys"`
}

type Layout struct {
	HashID   string  `json:"hash_id"`
	Revision string  `json:"revision"`
	Title    string  `json:"title"`
	Geometry string  `json:"geometry"`
	Layers   []Layer `json:"layers"`
}

// Ref identifies a layout revision on Oryx.
type Ref struct {
	HashID   string
	Revision string // "latest" when unknown
}

func (r Ref) String() string { return r.HashID + "/" + r.Revision }

// ParseRef accepts a layout hash ("Q5rEz"), "hash/revision", a firmware
// version string, or an Oryx URL (https://configure.zsa.io/voyager/layouts/Q5rEz/KE6Vl/0).
func ParseRef(s string) (Ref, error) {
	s = strings.TrimSpace(s)
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil {
			return Ref{}, err
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		for i, p := range parts {
			if p == "layouts" && i+1 < len(parts) {
				s = strings.Join(parts[i+1:], "/")
				break
			}
		}
	}
	parts := strings.Split(s, "/")
	if parts[0] == "" || strings.Contains(s, "://") {
		return Ref{}, fmt.Errorf("cannot parse layout reference %q", s)
	}
	ref := Ref{HashID: parts[0], Revision: "latest"}
	if len(parts) > 1 && parts[1] != "" {
		ref.Revision = parts[1]
	}
	return ref, nil
}

const query = `query getLayout($hashId: String!, $revisionId: String!, $geometry: String) {
  layout(hashId: $hashId, revisionId: $revisionId, geometry: $geometry) {
    title geometry
    revision { hashId layers { title position color keys } }
  }
}`

// Fetch downloads a layout from Oryx. The layout must be public (or the
// firmware's own revision, which Oryx serves to anyone with the IDs).
func Fetch(ctx context.Context, ref Ref, geometry string) (*Layout, error) {
	body, _ := json.Marshal(map[string]any{
		"query": query,
		"variables": map[string]any{
			"hashId": ref.HashID, "revisionId": ref.Revision, "geometry": geometry,
		},
	})
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, Endpoint, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "zsaview")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("oryx: HTTP %s", resp.Status)
	}
	var out struct {
		Data struct {
			Layout *struct {
				Title    string `json:"title"`
				Geometry string `json:"geometry"`
				Revision struct {
					HashID string `json:"hashId"`
					Layers []struct {
						Title    string            `json:"title"`
						Position int               `json:"position"`
						Color    *string           `json:"color"`
						Keys     []json.RawMessage `json:"keys"`
					} `json:"layers"`
				} `json:"revision"`
			} `json:"layout"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("oryx: bad response: %w", err)
	}
	if len(out.Errors) > 0 {
		return nil, fmt.Errorf("oryx: %s", out.Errors[0].Message)
	}
	l := out.Data.Layout
	if l == nil {
		return nil, fmt.Errorf("oryx: layout %s not found (is it public?)", ref)
	}
	res := &Layout{HashID: ref.HashID, Revision: l.Revision.HashID, Title: l.Title, Geometry: l.Geometry}
	for _, rl := range l.Revision.Layers {
		layer := Layer{Title: rl.Title, Position: rl.Position}
		if rl.Color != nil {
			layer.Color = *rl.Color
		}
		for _, raw := range rl.Keys {
			var k Key
			_ = json.Unmarshal(raw, &k) // one odd key shouldn't drop the layout
			layer.Keys = append(layer.Keys, k)
		}
		res.Layers = append(res.Layers, layer)
	}
	return res, nil
}

var safeID = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// cachePath is where a fetched layout revision is stored for offline use. The
// IDs end up in a file name and may come from the server, so odd ones are
// rejected.
func cachePath(ref Ref) (string, error) {
	if !safeID.MatchString(ref.HashID) || !safeID.MatchString(ref.Revision) {
		return "", fmt.Errorf("unexpected layout id %q", ref)
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "zsaview", ref.HashID+"-"+ref.Revision+".json"), nil
}

// LoadFile reads a cached layout, or one saved from `zsaview layout`, which
// wraps it as {"info": ..., "layout": ...}.
func LoadFile(path string) (*Layout, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var file struct {
		Layout
		Wrapped *Layout `json:"layout"`
	}
	if err := json.Unmarshal(b, &file); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	l := &file.Layout
	if file.Wrapped != nil {
		l = file.Wrapped
	}
	if len(l.Layers) == 0 {
		return nil, errors.New(path + ": no layers")
	}
	return l, nil
}

// saveCache stores l for offline use, readable only by the user: macros can
// hold typed secrets.
func saveCache(ref Ref, l *Layout) error {
	path, err := cachePath(ref)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(l, "", "  ")
	if err := os.WriteFile(path, b, 0o600); err != nil {
		return err
	}
	// Older versions created both with wider permissions.
	return errors.Join(os.Chmod(dir, 0o700), os.Chmod(path, 0o600))
}

// Download fetches from Oryx and caches the result. Like Load, it also
// returns where the layout came from.
func Download(ctx context.Context, ref Ref, geometry string) (*Layout, string, error) {
	l, err := Fetch(ctx, ref, geometry)
	if err != nil {
		return nil, "", err
	}
	_ = saveCache(ref, l)
	if ref.Revision == "latest" {
		_ = saveCache(Ref{ref.HashID, l.Revision}, l)
	}
	return l, "oryx", nil
}

// Load is Download, falling back to the cache. It returns where the layout
// came from ("oryx" or the cache path).
func Load(ctx context.Context, ref Ref, geometry string) (*Layout, string, error) {
	l, src, err := Download(ctx, ref, geometry)
	if err == nil {
		return l, src, nil
	}
	if cache, cerr := cachePath(ref); cerr == nil {
		if cached, cerr := LoadFile(cache); cerr == nil {
			return cached, cache, nil
		}
	}
	return nil, "", err
}
