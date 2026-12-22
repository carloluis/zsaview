package main

import (
	"slices"
	"testing"
)

func TestCommandAppliesAppArgsToRunOnly(t *testing.T) {
	for _, tc := range []struct {
		in, want []string
		cmd      string
	}{
		{nil, []string{"--overlay"}, "run"},
		{[]string{"--overlay=false"}, []string{"--overlay", "--overlay=false"}, "run"},
		{[]string{"run", "--sim"}, []string{"--overlay", "--sim"}, "run"},
		{[]string{"status"}, []string{}, "status"},
	} {
		cmd, args := command(tc.in, "--overlay")
		if cmd != tc.cmd || !slices.Equal(args, tc.want) {
			t.Errorf("%v: got %s %v, want %s %v", tc.in, cmd, args, tc.cmd, tc.want)
		}
	}
}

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
