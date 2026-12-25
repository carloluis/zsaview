package heatmap

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"zsaview/internal/state"
)

const saveEvery = 5 * time.Minute

// Start loads the totals of all files into store and, if record is set, keeps
// adding new presses to the first file until ctx is done. The returned channel
// is closed once everything is saved.
//
// Files are read in the background: one in a cloud folder may have to be
// downloaded first.
func Start(ctx context.Context, store *state.Store, files []string, record bool) <-chan struct{} {
	return start(ctx, store, files, record, saveEvery)
}

func start(ctx context.Context, store *state.Store, files []string, record bool, every time.Duration) <-chan struct{} {
	loaded, done := make(chan struct{}), make(chan struct{})
	record = record && len(files) > 0
	store.SetHeatmap(state.Heatmap{Recording: record})
	var loadErr error
	go func() {
		defer close(loaded)
		loadErr = load(store, files)
		report(store, record, loadErr)
	}()
	if !record {
		close(done)
		return done
	}

	events, unsub := store.Subscribe()
	go func() {
		defer close(done)
		defer unsub()
		pending := Counts{}
		save := func() error {
			if len(pending) == 0 {
				return nil
			}
			err := Add(files[0], pending)
			if err == nil {
				pending = Counts{}
			}
			return err // pending is kept for the next attempt
		}
		count := func(e state.Event) {
			if e.Type == "keydown" && e.Key != nil {
				pending.add(store.LayoutID(), e.Time.Format("2006-01"), *e.Layer, e.Key.Index, 1)
			}
		}
		tick := time.NewTicker(every)
		defer tick.Stop()
		// No saves until loaded: the load would count them a second time.
		var saves <-chan time.Time
		ready := loaded
		for {
			select {
			case e := <-events:
				count(e)
			case <-ready:
				ready, saves = nil, tick.C
			case <-saves:
				err := save()
				if err == nil || loadErr != nil && strings.Contains(loadErr.Error(), err.Error()) {
					err = loadErr // don't list the same problem twice
				} else {
					err = errors.Join(loadErr, err)
				}
				report(store, record, err)
			case <-ctx.Done():
				for len(events) > 0 {
					count(<-events)
				}
				if err := save(); err != nil {
					log.Printf("heatmap: %v", err)
				}
				return
			}
		}
	}()
	return done
}

func load(store *state.Store, files []string) error {
	var errs []error
	var seen []string
	for i, path := range files {
		if path = filepath.Clean(path); slices.Contains(seen, path) {
			continue
		}
		seen = append(seen, path)
		c, err := Load(path)
		if i == 0 && errors.Is(err, fs.ErrNotExist) {
			continue // created by the first save
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		totals := map[state.HeatKey]int{}
		c.each(func(layout, _ string, layer, key, n int) {
			totals[state.HeatKey{Layout: layout, Layer: layer, Key: key}] += n
		})
		store.AddTotals(totals)
	}
	return errors.Join(errs...)
}

// report puts err in the store for the menu bar, and logs it when it is new.
func report(store *state.Store, recording bool, err error) {
	h := state.Heatmap{Recording: recording}
	if err != nil {
		h.Error = err.Error()
	}
	if store.SetHeatmap(h) && err != nil {
		log.Printf("heatmap: %v", err)
	}
}
