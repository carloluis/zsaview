package main

import "testing"

func TestWantsHelp(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"-h"}, {"--overlay", "-help"}, {"keys", "--help"}} {
		if !wantsHelp(args) {
			t.Errorf("%v: want help", args)
		}
	}
	for _, args := range [][]string{nil, {"help-me"}, {"--overlay"}, {"--", "--help"}} {
		if wantsHelp(args) {
			t.Errorf("%v: unexpected help", args)
		}
	}
}
