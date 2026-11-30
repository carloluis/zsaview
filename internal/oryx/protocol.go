// Package oryx implements the host side of ZSA's Oryx raw-HID protocol, the
// one Keymapp and Oryx's live training use. See
// https://github.com/zsa/qmk_modules/blob/main/oryx/oryx.h
//
// Every report is ReportSize bytes: byte 0 is the command/event code, the rest
// are parameters, usually terminated by StopBit.
package oryx

import "fmt"

const (
	ReportSize = 32
	StopBit    = 0xFE

	VendorID = 0x3297 // ZSA Technology Labs

	// QMK raw HID interface.
	RawUsagePage = 0xFF60
	RawUsage     = 0x61
)

// Known ZSA product IDs.
var Products = map[uint16]string{
	0x1977: "Voyager",
	0x1969: "Moonlander",
	0x4974: "ErgoDox EZ",
	0xC6CE: "Planck EZ",
}

// Host → keyboard commands.
const (
	CmdGetFWVersion       byte = 0x00
	CmdPairingInit        byte = 0x01
	CmdPairingValidate    byte = 0x02
	CmdDisconnect         byte = 0x03
	CmdSetLayer           byte = 0x04
	CmdGetProtocolVersion byte = 0xFE
)

// Keyboard → host events.
const (
	EvtFWVersion          byte = 0x00
	EvtPairingInput       byte = 0x01
	EvtPairingKeyInput    byte = 0x02
	EvtPairingFailed      byte = 0x03
	EvtPairingSuccess     byte = 0x04
	EvtLayer              byte = 0x05
	EvtKeyDown            byte = 0x06
	EvtKeyUp              byte = 0x07
	EvtRGBControl         byte = 0x08
	EvtToggleSmartLayer   byte = 0x09
	EvtTriggerSmartLayer  byte = 0x0A
	EvtStatusLEDControl   byte = 0x0B
	EvtProtocolVersion    byte = 0xFE
	EvtError              byte = 0xFF
)

type EventKind int

const (
	KindUnknown EventKind = iota
	KindFirmware
	KindProtocol
	KindPairingSuccess
	KindPairingFailed
	KindPairingInput // legacy firmware asking for a key sequence
	KindLayer
	KindKeyDown
	KindKeyUp
	KindError
)

func (k EventKind) String() string {
	return [...]string{"unknown", "firmware", "protocol", "paired", "pairing_failed",
		"pairing_input", "layer", "keydown", "keyup", "error"}[k]
}

// Event is a decoded keyboard report.
type Event struct {
	Kind     EventKind
	Layer    int
	Row, Col int
	Firmware string
	Protocol int
	Code     int // error code for KindError, raw event byte for KindUnknown
}

func (e Event) String() string {
	switch e.Kind {
	case KindLayer:
		return fmt.Sprintf("layer %d", e.Layer)
	case KindKeyDown, KindKeyUp:
		return fmt.Sprintf("%s row=%d col=%d", e.Kind, e.Row, e.Col)
	case KindFirmware:
		return "firmware " + e.Firmware
	case KindProtocol:
		return fmt.Sprintf("protocol %d", e.Protocol)
	default:
		return fmt.Sprintf("%s (0x%02x)", e.Kind, e.Code)
	}
}

// Command builds a full-size report.
func Command(cmd byte, params ...byte) []byte {
	b := make([]byte, ReportSize)
	b[0] = cmd
	copy(b[1:], params)
	return b
}

// SetLayerCommand moves the keyboard to layer (on) or turns it off.
func SetLayerCommand(layer int, on bool) []byte {
	var flag byte
	if on {
		flag = 1
	}
	return Command(CmdSetLayer, flag, byte(layer))
}

// Decode parses one keyboard report.
func Decode(b []byte) Event {
	if len(b) == 0 {
		return Event{Kind: KindUnknown}
	}
	arg := func(i int) int {
		if i < len(b) {
			return int(b[i])
		}
		return 0
	}
	switch b[0] {
	case EvtFWVersion:
		end := 1
		for end < len(b) && b[end] != StopBit && b[end] != 0 {
			end++
		}
		return Event{Kind: KindFirmware, Firmware: string(b[1:end])}
	case EvtProtocolVersion:
		return Event{Kind: KindProtocol, Protocol: arg(1)}
	case EvtPairingSuccess:
		return Event{Kind: KindPairingSuccess}
	case EvtPairingFailed:
		return Event{Kind: KindPairingFailed}
	case EvtPairingInput, EvtPairingKeyInput:
		return Event{Kind: KindPairingInput, Code: int(b[0])}
	case EvtLayer:
		return Event{Kind: KindLayer, Layer: arg(1)}
	case EvtKeyDown:
		return Event{Kind: KindKeyDown, Col: arg(1), Row: arg(2)}
	case EvtKeyUp:
		return Event{Kind: KindKeyUp, Col: arg(1), Row: arg(2)}
	case EvtError:
		return Event{Kind: KindError, Code: arg(1)}
	}
	return Event{Kind: KindUnknown, Code: int(b[0])}
}
