package oryx

/*
#cgo darwin pkg-config: hidapi
#cgo linux pkg-config: hidapi-hidraw
#cgo windows LDFLAGS: -lhidapi
#include <stdlib.h>
#include <wchar.h>
#include <hidapi.h>

static int wlen(const wchar_t *s) { return s ? (int)wcslen(s) : 0; }
static wchar_t wat(const wchar_t *s, int i) { return s[i]; }
*/
import "C"

import (
	"errors"
	"sync"
	"time"
	"unsafe"
)

// Minimal binding to the system hidapi library (linked via pkg-config).

var initOnce sync.Once

func hidInit() {
	initOnce.Do(func() { C.hid_init() })
}

// DeviceInfo describes one HID interface of an attached device.
type DeviceInfo struct {
	Path      string `json:"path"`
	VendorID  uint16 `json:"vendor_id"`
	ProductID uint16 `json:"product_id"`
	Product   string `json:"product"`
	Serial    string `json:"serial"`
	UsagePage uint16 `json:"usage_page"`
	Usage     uint16 `json:"usage"`
	Interface int    `json:"interface"`
}

func wstr(s *C.wchar_t) string {
	n := int(C.wlen(s))
	r := make([]rune, n)
	for i := range n {
		r[i] = rune(C.wat(s, C.int(i)))
	}
	return string(r)
}

// Enumerate lists HID interfaces for vid (0 = any).
func Enumerate(vid, pid uint16) []DeviceInfo {
	hidInit()
	head := C.hid_enumerate(C.ushort(vid), C.ushort(pid))
	defer C.hid_free_enumeration(head)
	out := []DeviceInfo{}
	for p := head; p != nil; p = p.next {
		out = append(out, DeviceInfo{
			Path:      C.GoString(p.path),
			VendorID:  uint16(p.vendor_id),
			ProductID: uint16(p.product_id),
			Product:   wstr(p.product_string),
			Serial:    wstr(p.serial_number),
			UsagePage: uint16(p.usage_page),
			Usage:     uint16(p.usage),
			Interface: int(p.interface_number),
		})
	}
	return out
}

// FindRawHID returns the Oryx raw-HID interface of the first ZSA keyboard whose
// product ID is supported, or else of the first other one.
func FindRawHID(supported func(pid uint16) bool) (DeviceInfo, bool) {
	return pickRawHID(Enumerate(VendorID, 0), supported)
}

func pickRawHID(devs []DeviceInfo, supported func(pid uint16) bool) (DeviceInfo, bool) {
	var best DeviceInfo
	bestScore := 0
	for _, d := range devs {
		score := 0
		switch {
		case d.UsagePage == RawUsagePage && d.Usage == RawUsage:
			score = 2
		case d.UsagePage >= 0xFF00: // another vendor-defined interface
			score = 1
		default:
			continue
		}
		if supported(d.ProductID) {
			score += 2
		}
		if score > bestScore {
			best, bestScore = d, score
		}
	}
	return best, bestScore > 0
}

// Device is an open HID handle. Read and Write may be used from different
// goroutines.
type Device struct {
	mu sync.Mutex
	h  *C.hid_device
}

func Open(path string) (*Device, error) {
	hidInit()
	cp := C.CString(path)
	defer C.free(unsafe.Pointer(cp))
	h := C.hid_open_path(cp)
	if h == nil {
		return nil, errors.New("hid_open_path: " + wstr(C.hid_error(nil)))
	}
	return &Device{h: h}, nil
}

func (d *Device) err(op string) error {
	return errors.New(op + ": " + wstr(C.hid_error(d.h)))
}

// Write sends one report (without report ID; it is added here).
func (d *Device) Write(report []byte) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.h == nil {
		return errors.New("device closed")
	}
	buf := append([]byte{0}, report...) // report ID 0: QMK raw HID is unnumbered
	if C.hid_write(d.h, (*C.uchar)(&buf[0]), C.size_t(len(buf))) < 0 {
		return d.err("hid_write")
	}
	return nil
}

// Read waits up to timeout for one report; n == 0 means timeout.
func (d *Device) Read(buf []byte, timeout time.Duration) (int, error) {
	if d.h == nil {
		return 0, errors.New("device closed")
	}
	n := C.hid_read_timeout(d.h, (*C.uchar)(&buf[0]), C.size_t(len(buf)), C.int(timeout.Milliseconds()))
	if n < 0 {
		return 0, d.err("hid_read")
	}
	return int(n), nil
}

func (d *Device) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.h != nil {
		C.hid_close(d.h)
		d.h = nil
	}
}
