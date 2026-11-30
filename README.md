# zsaview

A small cross-platform (Fyne) Keymapp-style viewer for a **ZSA Voyager** connected over USB.
It shows your Oryx layout, follows the active layer and highlights keys as you press them.
All internal state can be queried from the shell.

## How it works

- **Live events**: speaks ZSA's [Oryx raw-HID protocol](https://github.com/zsa/qmk_modules/blob/main/oryx/oryx.h)
  (usage page `0xFF60`, 32-byte reports) through the system **hidapi** library. After `PAIRING_INIT` the
  keyboard streams `LAYER`, `KEYDOWN` and `KEYUP` (matrix row/col) events.
- **Layout**: the keyboard reports its firmware id (`layoutHash/revision`). zsaview fetches that exact
  revision from Oryx's GraphQL API (`oryx.zsa.io/graphql`) and caches it in `~/Library/Caches/zsaview/`
  for offline use. Override it with `--layout` or `--layout-file`.
- **CLI**: the running app serves newline-delimited JSON on a Unix socket. The same binary acts as the client.

Your keyboard firmware must come from Oryx (any recent layout). Keymapp and zsaview can run at the same time.

## Build

Requires Go, a C toolchain, `pkg-config` and `hidapi` (`brew install hidapi pkgconf`).

```sh
go build -o zsaview .
```

## Run

```sh
./zsaview                         # window; layout auto-detected from the keyboard
./zsaview --on-top                # overlay mode
./zsaview --layout https://configure.zsa.io/voyager/layouts/Q5rEz/latest/0
./zsaview --headless              # no window, CLI only
./zsaview --sim --sim-firmware Q5rEz/latest   # no hardware needed
```

Click a layer button to preview it. The view snaps back on the next layer change from the keyboard.

The colour square before the layer name shows the layer's colour. Configure it with `--layer-swatch`:
- `palette` (default): the layer's Oryx colour if set, otherwise a fixed colour per layer.
  Replace those fallback colours with `--layer-colors 0=#5e81ac,1=#a3be8c`.
- `oryx`: shown only when the layer has a colour in Oryx.
- `off`: never shown.

## Query from the shell

```sh
zsaview status                     # device, layout, active layer, pressed keys, stats
zsaview layer | jq -r .title       # active layer name
zsaview keys | jq -r '.keys[] | "\(.index) \(.tap) \(.hold // "")"'
zsaview keys 1                     # keys of layer 1 (transparent keys resolved)
zsaview pressed
zsaview watch | jq -c 'select(.type=="layer")'   # stream events
zsaview set-layer 2                # move the keyboard to layer 2
zsaview reload                     # re-fetch the layout from Oryx
zsaview devices                    # list ZSA HID interfaces
zsaview inject tap 13              # --sim only: tap key 13 (also: keydown/keyup K, layer N)
```

The socket is `$ZSAVIEW_SOCKET`, or `$TMPDIR/zsaview.sock` if that is unset. Every command accepts `--socket PATH`.

Key indices are Oryx order (`k00`–`k51`): left half rows top to bottom, then left thumbs (24, 25),
right half rows, then right thumbs (50, 51).

## Layout

```
main.go                  CLI entry (run + client commands)
internal/oryx            protocol encode/decode + hidapi cgo binding
internal/device          USB session (pairing, reconnect) and simulator
internal/keyboard        Voyager matrix → physical geometry
internal/layout          Oryx GraphQL fetch/cache, keycode labels
internal/state           thread-safe store + event subscriptions
internal/ipc             Unix-socket JSON server/client
internal/gui             Fyne window
```
