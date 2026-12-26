package oryx

import "testing"

func TestDecode(t *testing.T) {
	fw := Command(EvtFWVersion, []byte("Q5rEz/KE6Vl")...)
	fw[12] = StopBit
	cases := []struct {
		name string
		in   []byte
		want Event
	}{
		{"firmware", fw, Event{Kind: KindFirmware, Firmware: "Q5rEz/KE6Vl"}},
		{"protocol", Command(EvtProtocolVersion, 6, StopBit), Event{Kind: KindProtocol, Protocol: 6}},
		{"layer", Command(EvtLayer, 3, StopBit), Event{Kind: KindLayer, Layer: 3}},
		{"keydown col,row order", Command(EvtKeyDown, 5, 11, StopBit), Event{Kind: KindKeyDown, Col: 5, Row: 11}},
		{"keyup", Command(EvtKeyUp, 1, 0, StopBit), Event{Kind: KindKeyUp, Col: 1, Row: 0}},
		{"paired", Command(EvtPairingSuccess, StopBit), Event{Kind: KindPairingSuccess}},
		{"error", Command(EvtError, 0xFF), Event{Kind: KindError, Code: 0xFF}},
		{"unknown", Command(0x42), Event{Kind: KindUnknown, Code: 0x42}},
	}
	for _, c := range cases {
		if got := Decode(c.in); got != c.want {
			t.Errorf("%s: got %+v want %+v", c.name, got, c.want)
		}
	}
}

func TestSetLayerCommand(t *testing.T) {
	b := SetLayerCommand(2, true)
	if len(b) != ReportSize || b[0] != CmdSetLayer || b[1] != 1 || b[2] != 2 {
		t.Fatalf("bad set-layer report: %v", b[:4])
	}
}

func TestPickRawHID(t *testing.T) {
	const voyager, moonlander = 0x1977, 0x1969
	dev := func(path string, pid, page, usage uint16) DeviceInfo {
		return DeviceInfo{Path: path, ProductID: pid, UsagePage: page, Usage: usage}
	}
	moonKeys := dev("moon-keys", moonlander, 1, 6)
	moonRaw := dev("moon-raw", moonlander, RawUsagePage, RawUsage)
	voyKeys := dev("voy-keys", voyager, 1, 6)
	voyOther := dev("voy-other", voyager, 0xFF31, 0x74)
	voyRaw := dev("voy-raw", voyager, RawUsagePage, RawUsage)
	for _, tc := range []struct {
		devs []DeviceInfo
		want string
	}{
		{[]DeviceInfo{moonKeys, moonRaw, voyKeys, voyOther, voyRaw}, "voy-raw"},
		{[]DeviceInfo{moonRaw, voyOther}, "voy-other"},
		{[]DeviceInfo{moonKeys, moonRaw}, "moon-raw"},
		{[]DeviceInfo{moonRaw, voyKeys}, "moon-raw"},
		{[]DeviceInfo{voyKeys}, ""},
	} {
		got, ok := pickRawHID(tc.devs, func(pid uint16) bool { return pid == voyager })
		if got.Path != tc.want || ok != (tc.want != "") {
			t.Errorf("%+v: got %q, %v; want %q", tc.devs, got.Path, ok, tc.want)
		}
	}
}
