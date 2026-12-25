//go:build darwin

package gui

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -Wno-deprecated-declarations
#cgo LDFLAGS: -framework Cocoa -framework OpenGL
#import <Cocoa/Cocoa.h>

static id zsvObserver;
static double zsvPosX = 0.5;
static double zsvPosY = 0.02;
static int zsvFollow = 1;

static void zsvPosition(NSWindow *w, double px, double py) {
	NSScreen *s = [NSScreen mainScreen];
	if (!s) s = [[NSScreen screens] firstObject];
	NSRect vf = s.visibleFrame;
	NSSize sz = w.frame.size;
	CGFloat x = vf.origin.x + MAX(vf.size.width - sz.width, 0) * px;
	CGFloat y = vf.origin.y + MAX(vf.size.height - sz.height, 0) * py;
	[w setFrameOrigin:NSMakePoint(round(x), round(y))];
}

static void zsvSetOptions(NSWindow *w, double px, double py, int follow) {
	zsvPosX = px;
	zsvPosY = py;
	zsvFollow = follow;
	zsvPosition(w, px, py);
}

// zsvSetup turns a regular window into a click-through HUD.
static void zsvSetup(uintptr_t ptr, double px, double py, double alpha, int follow, int dock) {
	NSWindow *w = (__bridge NSWindow *)(void *)ptr;
	// An accessory app has no Dock icon / Cmd-Tab entry and never becomes the
	// active app. GLFW starts us as a regular one.
	if (!dock) [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
	w.styleMask = NSWindowStyleMaskBorderless;
	w.opaque = NO;
	w.backgroundColor = NSColor.clearColor;
	w.hasShadow = NO;
	w.ignoresMouseEvents = YES;
	w.level = NSScreenSaverWindowLevel;
	w.collectionBehavior = NSWindowCollectionBehaviorCanJoinAllSpaces |
		NSWindowCollectionBehaviorFullScreenAuxiliary |
		NSWindowCollectionBehaviorStationary |
		NSWindowCollectionBehaviorIgnoresCycle;
	w.alphaValue = alpha;
	zsvSetOptions(w, px, py, follow);
	[w orderFrontRegardless];
	[NSApp deactivate];

	if (!zsvObserver) {
		__weak NSWindow *weak = w;
		zsvObserver = [[[NSWorkspace sharedWorkspace] notificationCenter]
			addObserverForName:NSWorkspaceDidActivateApplicationNotification
			object:nil queue:[NSOperationQueue mainQueue]
			usingBlock:^(NSNotification *n) {
				// Wait a beat so the activated app's window is key on its screen.
				dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 150 * NSEC_PER_MSEC), dispatch_get_main_queue(), ^{
					NSWindow *win = weak;
					if (win && zsvFollow) zsvPosition(win, zsvPosX, zsvPosY);
				});
			}];
	}
}

static void zsvUpdateOptions(uintptr_t ptr, double px, double py, int follow) {
	NSWindow *w = (__bridge NSWindow *)(void *)ptr;
	zsvSetOptions(w, px, py, follow);
}

// zsvClearSurface makes the current GL surface non-opaque so pixels drawn
// with alpha < 1 show the desktop through. Requires the window's context to
// be current.
static int zsvClearSurface(uintptr_t ptr) {
	NSWindow *w = (__bridge NSWindow *)(void *)ptr;
	NSOpenGLContext *ctx = [NSOpenGLContext currentContext];
	if (!ctx || ctx.view != w.contentView) return 0;
	GLint zero = 0;
	[ctx setValues:&zero forParameter:NSOpenGLContextParameterSurfaceOpacity];
	return 1;
}

static void zsvSetAlpha(uintptr_t ptr, double alpha, double secs) {
	NSWindow *w = (__bridge NSWindow *)(void *)ptr;
	[NSAnimationContext runAnimationGroup:^(NSAnimationContext *c) {
		c.duration = secs;
		w.animator.alphaValue = alpha;
	} completionHandler:nil];
}

static void zsvSetVisible(uintptr_t ptr, int visible) {
	NSWindow *w = (__bridge NSWindow *)(void *)ptr;
	if (visible) [w orderFrontRegardless]; else [w orderOut:nil];
}

static void zsvLeave(void) {
	[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
}
*/
import "C"

import (
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver"
)

type macOverlay struct{ w fyne.Window }

func newNativeOverlay(w fyne.Window) nativeOverlay { return &macOverlay{w: w} }

func (m *macOverlay) nsWindow() uintptr {
	var h uintptr
	if nw, ok := m.w.(driver.NativeWindow); ok {
		nw.RunNative(func(ctx any) {
			if mc, ok := ctx.(driver.MacWindowContext); ok {
				h = mc.NSWindow
			}
		})
	}
	return h
}

func (m *macOverlay) setup(o OverlayOptions) (bool, error) {
	h := m.nsWindow()
	if h == 0 {
		return false, errNotReady
	}
	follow := 0
	if o.Follow {
		follow = 1
	}
	dock := 0
	if o.Dock {
		dock = 1
	}
	C.zsvSetup(C.uintptr_t(h), C.double(o.PosX), C.double(o.PosY), C.double(o.Opacity), C.int(follow), C.int(dock))

	transparent := false
	// Fyne's glfw window exposes RunWithContext, which makes its GL context current.
	if rc, ok := m.w.(interface{ RunWithContext(func()) }); ok {
		rc.RunWithContext(func() { transparent = C.zsvClearSurface(C.uintptr_t(h)) == 1 })
	}
	return transparent, nil
}

func (m *macOverlay) setOptions(o OverlayOptions) error {
	h := m.nsWindow()
	if h == 0 {
		return errNotReady
	}
	follow := 0
	if o.Follow {
		follow = 1
	}
	C.zsvUpdateOptions(C.uintptr_t(h), C.double(o.PosX), C.double(o.PosY), C.int(follow))
	return nil
}

func (m *macOverlay) setAlpha(alpha float64, d time.Duration) {
	if h := m.nsWindow(); h != 0 {
		C.zsvSetAlpha(C.uintptr_t(h), C.double(alpha), C.double(d.Seconds()))
	}
}

func (m *macOverlay) leave() { C.zsvLeave() }

func (m *macOverlay) setVisible(v bool) {
	if h := m.nsWindow(); h != 0 {
		vis := 0
		if v {
			vis = 1
		}
		C.zsvSetVisible(C.uintptr_t(h), C.int(vis))
	}
}
