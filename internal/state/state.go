// Package state is the single source of truth for keyboard state. The device
// runner writes to it; the GUI and the CLI server read from it and subscribe
// to change events.
package state

import (
	"cmp"
	"math"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"zsaview/internal/keyboard"
	"zsaview/internal/layout"
)

// MaxLayer is the highest layer number: QMK tracks at most 32 layers.
const MaxLayer = 31

type Device struct {
	Connected bool   `json:"connected"`
	Mode      string `json:"mode"` // "usb" or "sim"
	Product   string `json:"product,omitempty"`
	ProductID uint16 `json:"product_id,omitempty"`
	Path      string `json:"path,omitempty"`
	Firmware  string `json:"firmware,omitempty"`
	Protocol  int    `json:"protocol,omitempty"`
	Paired    bool   `json:"paired"`
	Status    string `json:"status"`
}

type LayoutInfo struct {
	Loaded   bool   `json:"loaded"`
	Source   string `json:"source,omitempty"`
	HashID   string `json:"hash_id,omitempty"`
	Revision string `json:"revision,omitempty"`
	Title    string `json:"title,omitempty"`
	Geometry string `json:"geometry"`
	Error    string `json:"error,omitempty"`
}

type LayerInfo struct {
	Index int    `json:"index"`
	Title string `json:"title"`
	Color string `json:"color,omitempty"`
}

// KeyView is a key as it currently behaves on a given layer.
type KeyView struct {
	Index       int         `json:"index"`
	Name        string      `json:"name"` // matrix label, kNN
	Row         int         `json:"row"`
	Col         int         `json:"col"`
	X           float64     `json:"x"`
	Y           float64     `json:"y"`
	Tap         string      `json:"tap"`
	CustomLabel bool        `json:"-"` // Tap was written by the user in Oryx
	Hold        string      `json:"hold,omitempty"`
	DoubleTap   string      `json:"double_tap,omitempty"`
	TapHold     string      `json:"tap_hold,omitempty"`
	Code        string      `json:"code,omitempty"`
	FromLayer   int         `json:"from_layer"` // differs from the viewed layer for transparent keys
	Transparent bool        `json:"transparent,omitempty"`
	LayerSwitch bool        `json:"layer_switch,omitempty"`
	Kind        layout.Kind `json:"-"`
	Color       string      `json:"color,omitempty"`
	Pressed     bool        `json:"pressed"`
	Presses     int         `json:"presses"`       // since zsaview started
	Total       int         `json:"total_presses"` // including the heatmap files
}

type Stats struct {
	KeyPresses   int       `json:"key_presses"`
	LayerChanges int       `json:"layer_changes"`
	StartedAt    time.Time `json:"started_at"`
	LastEventAt  time.Time `json:"last_event_at,omitzero"`
}

// Snapshot is the queryable summary of the whole state.
type Snapshot struct {
	Device  Device      `json:"device"`
	Layout  LayoutInfo  `json:"layout"`
	Layer   LayerInfo   `json:"layer"`
	Layers  []LayerInfo `json:"layers"`
	Pressed []KeyView   `json:"pressed"`
	Stats   Stats       `json:"stats"`
	Private bool        `json:"private"` // key presses are being ignored
	Heatmap Heatmap     `json:"heatmap"`
}

// Heatmap is the state of the heatmap files.
type Heatmap struct {
	Recording bool   `json:"recording"`
	Error     string `json:"error,omitempty"`
}

// HeatKey identifies a key's total. Layouts are kept apart: another layout has
// other keys in the same places.
type HeatKey struct {
	Layout     string
	Layer, Key int
}

// Event is published to subscribers on every change.
type Event struct {
	Type  string    `json:"type"` // device, layout, layer, keydown, keyup, private, heatmap
	Time  time.Time `json:"time"`
	Layer *int      `json:"layer,omitempty"`
	Title string    `json:"title,omitempty"`
	Key   *KeyView  `json:"key,omitempty"`
	Row   *int      `json:"row,omitempty"`
	Col   *int      `json:"col,omitempty"`
	Info  string    `json:"info,omitempty"`
}

type Store struct {
	mu      sync.RWMutex
	geo     *keyboard.Geometry
	device  Device
	layout  *layout.Layout
	info    LayoutInfo
	layer   int
	pressed map[[2]int]bool
	presses map[[2]int]int // [layer, key index]
	totals  map[HeatKey]int
	heatmap Heatmap
	private bool
	stats   Stats
	subs    map[int]chan Event
	nextSub int
}

func New(geo *keyboard.Geometry) *Store {
	return &Store{
		geo:     geo,
		pressed: map[[2]int]bool{},
		presses: map[[2]int]int{},
		totals:  map[HeatKey]int{},
		subs:    map[int]chan Event{},
		info:    LayoutInfo{Geometry: geo.Name},
		stats:   Stats{StartedAt: time.Now()},
	}
}

func (s *Store) Geometry() *keyboard.Geometry { return s.geo }

// Subscribe returns a buffered event channel; slow consumers drop events.
func (s *Store) Subscribe() (<-chan Event, func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.nextSub
	s.nextSub++
	ch := make(chan Event, 256)
	s.subs[id] = ch
	return ch, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if c, ok := s.subs[id]; ok {
			delete(s.subs, id)
			close(c)
		}
	}
}

// publish must be called with s.mu held.
func (s *Store) publish(e Event) {
	e.Time = time.Now()
	for _, ch := range s.subs {
		select {
		case ch <- e:
		default:
		}
	}
}

func (s *Store) UpdateDevice(f func(d *Device)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	before := s.device
	f(&s.device)
	if !s.device.Connected {
		clear(s.pressed)
	}
	if s.device != before {
		s.publish(Event{Type: "device", Info: s.device.Status})
	}
}

func (s *Store) Device() Device {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.device
}

func (s *Store) SetLayout(l *layout.Layout, source string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.layout = l
	s.info = LayoutInfo{Loaded: true, Source: source, HashID: l.HashID, Revision: l.Revision,
		Title: l.Title, Geometry: s.geo.Name}
	s.publish(Event{Type: "layout", Title: l.Title, Info: source})
}

func (s *Store) SetLayoutError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.info.Error = err.Error()
	s.publish(Event{Type: "layout", Info: "error: " + err.Error()})
}

func (s *Store) SetLayer(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n != s.layer {
		s.stats.LayerChanges++
	}
	s.layer = n
	s.stats.LastEventAt = time.Now()
	s.publish(Event{Type: "layer", Layer: &n, Title: s.layerTitle(n)})
}

// SetPrivate turns private mode on or off. While it is on, key presses leave no
// trace: no events, held keys, counts or timestamps. Layers are still tracked.
func (s *Store) SetPrivate(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.private == on {
		return
	}
	s.private = on
	clear(s.pressed)
	info := "off"
	if on {
		info = "on"
	}
	s.publish(Event{Type: "private", Info: info})
}

// layoutID is the Oryx ID of the layout that the keyboard is running. That is
// the firmware's, whatever layout is being shown.
func (s *Store) layoutID() string {
	if id, _, _ := strings.Cut(s.device.Firmware, "/"); id != "" {
		return id
	}
	if s.info.HashID != "" {
		return s.info.HashID
	}
	return "unknown"
}

func (s *Store) LayoutID() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.layoutID()
}

// AddTotals adds presses from earlier sessions.
func (s *Store) AddTotals(totals map[HeatKey]int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, n := range totals {
		s.totals[k] += n
	}
	s.publish(Event{Type: "heatmap", Info: "loaded"})
}

// SetHeatmap updates the state of the heatmap files and reports whether it
// changed.
func (s *Store) SetHeatmap(h Heatmap) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.heatmap == h {
		return false
	}
	s.heatmap = h
	s.publish(Event{Type: "heatmap", Info: h.Error})
	return true
}

// KeyTotal is how often a key was pressed on a layer.
type KeyTotal struct {
	Layer   int     `json:"layer"`
	Index   int     `json:"index"`
	Tap     string  `json:"tap"`
	Hold    string  `json:"hold,omitempty"`
	Presses int     `json:"presses"`
	Percent float64 `json:"percent"` // of all presses
}

// Totals lists the current layout's keys, most used first.
func (s *Store) Totals() (layout string, all int, keys []KeyTotal) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	layout = s.layoutID()
	keys = []KeyTotal{}
	for k, n := range s.totals {
		if k.Layout != layout || k.Key < 0 || k.Key >= len(s.geo.Keys) || n <= 0 {
			continue
		}
		all += n
		kv := s.keyView(k.Layer, k.Key)
		keys = append(keys, KeyTotal{Layer: k.Layer, Index: k.Key, Tap: kv.Tap, Hold: kv.Hold, Presses: n})
	}
	for i := range keys {
		keys[i].Percent = math.Round(1000*float64(keys[i].Presses)/float64(all)) / 10
	}
	slices.SortFunc(keys, func(a, b KeyTotal) int {
		return cmp.Or(b.Presses-a.Presses, a.Layer-b.Layer, a.Index-b.Index)
	})
	return layout, all, keys
}

// Key records a key transition reported at matrix row/col.
func (s *Store) Key(row, col int, down bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.private {
		return
	}
	pos := [2]int{row, col}
	if !down && !s.pressed[pos] {
		return // pressed in private mode or before connecting
	}
	typ := "keyup"
	if down {
		typ = "keydown"
		s.pressed[pos] = true
		s.stats.KeyPresses++
	} else {
		delete(s.pressed, pos)
	}
	s.stats.LastEventAt = time.Now()
	layer := s.layer
	e := Event{Type: typ, Layer: &layer, Row: &row, Col: &col}
	if idx, ok := s.geo.Index(row, col); ok {
		if down {
			s.presses[[2]int{s.layer, idx}]++
			s.totals[HeatKey{s.layoutID(), s.layer, idx}]++
		}
		kv := s.keyView(s.layer, idx)
		e.Key = &kv
	}
	s.publish(e)
}

func (s *Store) layerTitle(n int) string {
	if s.layout != nil {
		for _, l := range s.layout.Layers {
			if l.Position == n {
				return l.Title
			}
		}
	}
	return ""
}

func (s *Store) layerByPos(n int) *layout.Layer {
	if s.layout == nil {
		return nil
	}
	for i := range s.layout.Layers {
		if s.layout.Layers[i].Position == n {
			return &s.layout.Layers[i]
		}
	}
	return nil
}

func (s *Store) layers() []LayerInfo {
	var out []LayerInfo
	if s.layout != nil {
		for _, l := range s.layout.Layers {
			out = append(out, LayerInfo{Index: l.Position, Title: l.Title, Color: l.Color})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Index < out[j].Index })
	return out
}

func (s *Store) layerInfo(n int) LayerInfo {
	li := LayerInfo{Index: n, Title: s.layerTitle(n)}
	if l := s.layerByPos(n); l != nil {
		li.Color = l.Color
	}
	return li
}

// keyView resolves key idx on layer n; transparent keys fall through to the
// nearest lower layer that defines them (an approximation: the firmware uses
// whichever lower layers are actually active).
func (s *Store) keyView(n, idx int) KeyView {
	gk := s.geo.Keys[idx]
	kv := KeyView{Index: idx, Name: s.geo.Label(idx), Row: gk.Row, Col: gk.Col, X: gk.X, Y: gk.Y,
		FromLayer: n, Pressed: s.pressed[[2]int{gk.Row, gk.Col}], Presses: s.presses[[2]int{n, idx}],
		Total: s.totals[HeatKey{s.layoutID(), n, idx}]}
	if s.layout == nil {
		kv.Tap = kv.Name
		return kv
	}
	title := s.layerTitle
	for ln := min(n, MaxLayer); ln >= 0; ln-- {
		l := s.layerByPos(ln)
		if l == nil || idx >= len(l.Keys) {
			continue
		}
		k := l.Keys[idx]
		if k.IsTransparent() && ln > 0 {
			kv.Transparent = true
			continue
		}
		kv.FromLayer = ln
		kv.Tap = k.Tap.Label(title)
		if k.CustomLabel != "" {
			kv.Tap, kv.CustomLabel = k.CustomLabel, true
		}
		kv.Hold = k.Hold.Label(title)
		kv.DoubleTap = k.DoubleTap.Label(title)
		kv.TapHold = k.TapHold.Label(title)
		if k.Tap != nil {
			kv.Code = k.Tap.Code
		}
		kv.LayerSwitch = k.Tap.IsLayerSwitch() || k.Hold.IsLayerSwitch()
		kv.Kind = k.Kind()
		kv.Color = k.GlowColor
		break
	}
	return kv
}

// Keys returns every key as it behaves on layer n (n < 0: the active layer).
func (s *Store) Keys(n int) (int, []KeyView) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if n < 0 {
		n = s.layer
	}
	out := make([]KeyView, len(s.geo.Keys))
	for i := range s.geo.Keys {
		out[i] = s.keyView(n, i)
	}
	return n, out
}

func (s *Store) Layer() LayerInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.layerInfo(s.layer)
}

func (s *Store) Layers() []LayerInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.layers()
}

func (s *Store) Layout() (*layout.Layout, LayoutInfo) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.layout, s.info
}

func (s *Store) Pressed() []KeyView {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.pressedViews()
}

func (s *Store) pressedViews() []KeyView {
	out := []KeyView{}
	for pos := range s.pressed {
		if idx, ok := s.geo.Index(pos[0], pos[1]); ok {
			out = append(out, s.keyView(s.layer, idx))
		} else {
			out = append(out, KeyView{Index: -1, Row: pos[0], Col: pos[1], Pressed: true})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Index < out[j].Index })
	return out
}

func (s *Store) Snapshot() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return Snapshot{
		Device:  s.device,
		Layout:  s.info,
		Layer:   s.layerInfo(s.layer),
		Layers:  s.layers(),
		Pressed: s.pressedViews(),
		Stats:   s.stats,
		Private: s.private,
		Heatmap: s.heatmap,
	}
}
