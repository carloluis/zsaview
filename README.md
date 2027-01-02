# zsaview

[![CI](https://github.com/carloluis/zsaview/actions/workflows/ci.yml/badge.svg)](https://github.com/carloluis/zsaview/actions/workflows/ci.yml)

A small cross-platform (Fyne) Keymapp-style viewer for a **ZSA Voyager** connected over USB.
It shows your Oryx layout, follows the active layer and highlights keys as you press them.
All internal state can be queried from the shell.
Other ZSA keyboards are not supported: zsaview says so in the window and menu bar, and doesn't connect to them.

## How it works

- **Live events**: speaks ZSA's [Oryx raw-HID protocol](https://github.com/zsa/qmk_modules/blob/main/oryx/oryx.h)
  (usage page `0xFF60`, 32-byte reports) through the system **hidapi** library. After `PAIRING_INIT` the
  keyboard streams `LAYER`, `KEYDOWN` and `KEYUP` (matrix row/col) events.
- **Layout**: the keyboard reports its firmware id (`layoutHash/revision`). zsaview fetches that exact
  revision from Oryx's GraphQL API (`oryx.zsa.io/graphql`) and caches it in `~/Library/Caches/zsaview/`
  for offline use. If the layout is neither downloadable nor cached, zsaview keeps retrying, at first after
  5 seconds and then less often, up to every 5 minutes. Override it with `--layout` or `--layout-file`.
- **CLI**: the running app serves newline-delimited JSON on a Unix socket. The same binary acts as the client.

Your keyboard firmware must come from Oryx (any recent layout). Keymapp and zsaview can run at the same time.

## Build

Requires Go, a C toolchain, `pkg-config` and `hidapi` (`brew install hidapi pkgconf`).

```sh
make            # build ./zsaview (same as: go build -o zsaview .)
make help       # list all targets
make install    # build and copy to ~/.local/bin (override with BINDIR=DIR)
make test       # go test ./...
make check      # vet + test
make sim        # run with a simulated keyboard (LAYOUT=hash/revision, ARGS="--overlay ...")
make overlay    # build and start the overlay (ARGS="--overlay-pos top-right ...")
```

On macOS the Makefile passes `-Wl,-no_warn_duplicate_libraries` to the linker. This silences the harmless
`ld: warning: ignoring duplicate libraries: '-lobjc'`, which appears because Go links `-lobjc` once per
Objective-C cgo package. It needs Xcode 15 or later.

## Run

```sh
./zsaview                         # window; layout auto-detected from the keyboard
./zsaview --split-gap 0           # narrow window: no space between the halves
./zsaview --font "Menlo"          # another label font
./zsaview --on-top                # window that stays above other windows
./zsaview --overlay               # overlay mode
./zsaview --layout https://configure.zsa.io/voyager/layouts/Q5rEz/latest/0
./zsaview --headless              # no window, CLI only
./zsaview --sim --sim-firmware Q5rEz/latest   # no hardware needed
```

Click a layer button to preview it. The view snaps back on the next layer change from the keyboard.

### Overlay mode

`--overlay` shows the live layout as a HUD above every app, inspired by
[zsa-layout-overlay](https://github.com/nestoralonsovina/zsa-layout-overlay). On macOS the window is:
- borderless and translucent
- click-through: clicks pass to the apps underneath
- above full-screen apps and on every Space
- missing from the Dock and Cmd-Tab, and never takes focus (unless `--dock` is on)

Because it can't be clicked, you control it from the menu bar icon (see below) or the shell:

```sh
./zsaview --overlay                                   # bottom-center, always visible
./zsaview --overlay --overlay-fade 3s                 # fade out after 3 s without key/layer activity
./zsaview --overlay --overlay-pos top-right --overlay-scale 0.6 --overlay-bg 0.3
./zsaview --overlay --overlay-name=false --overlay-swatch=false   # keys only, smallest footprint
zsaview toggle                                        # hide/show (also: show, hide)
zsaview set-overlay pos=top-left scale=0.6            # update without restarting
zsaview set-overlay fade=3s bg=0.3                    # combine any overlay properties
zsaview quit
```

Switch between the overlay and the normal window at any time, without restarting:

```sh
zsaview mode overlay                                  # also: window, toggle; or "Overlay mode" in the menu bar menu
```

zsaview reopens in the mode you last switched to. `--overlay` and `--overlay=false` override that for one run.

| Flag | Default | Meaning |
|---|---|---|
| `--overlay-opacity` | `0.92` | whole-window opacity (0.1–1) |
| `--overlay-bg` | `0.6` | backdrop opacity behind the keys (0–1) |
| `--overlay-scale` | `1` | size multiplier (0.3–3), base size 700×290 at the default split gap |
| `--overlay-pos` | `bottom` | `top-left`, `top`, `top-right`, `left`, `center`, `right`, `bottom-left`, `bottom`, `bottom-right`, or `X,Y` in percent of the visible screen (`0,0` is bottom-left) |
| `--overlay-name` | `true` | show the active layer's name |
| `--overlay-swatch` | `true` | show the layer colour square (colour rules from `--layer-swatch`). With both off, the header row is removed and the overlay shrinks to the keyboard |
| `--overlay-fade` | `0` | fade out after this much inactivity (`0` = never) |
| `--overlay-follow` | `true` | move to the screen of the focused app |
| `--dock` | `false` (`true` in `zsaview.app`) | keep a Dock icon and Cmd-Tab entry. The overlay then doesn't show over full-screen apps |

Overlay properties can be updated while the app is running with
`zsaview set-overlay NAME=VALUE ...`. `NAME` may omit the `overlay-` prefix:
`pos` (`position`), `scale`, `fade`, `opacity`, `bg` (`background`), `follow`,
`name`, or `swatch`. Boolean values accept `true` or `false`, and invalid
updates are rejected without changing the running overlay.

`pos` and `follow` only take effect on macOS. On other platforms the overlay is a borderless, always-on-top window that still receives clicks.

The colour square before the layer name shows the layer's colour. Configure it with `--layer-swatch`:
- `palette` (default): the layer's Oryx colour if set, otherwise a fixed colour per layer.
  Replace those fallback colours with `--layer-colors 0=#5e81ac,1=#a3be8c`.
- `oryx`: shown only when the layer has a colour in Oryx.
- `off`: never shown.

### Menu bar icon

In window and overlay mode, a menu bar (system tray) icon shows the active layer's number on its colour.
Its menu shows or hides zsaview, switches between window and overlay, turns private mode, the heatmap and
[key icons](#key-icons) on and off, switches the theme, sets the split gap, resets saved changes and quits.
In overlay mode it also changes position, scale, backdrop, auto-hide, follow, layer name and colour. Disable it
with `--tray=false`.

The icon turns grey with a dash while no keyboard is connected. Keyboard and layout errors appear at the top of
the menu, marked ⚠.

On macOS, `make app` builds `build/zsaview.app`, which starts in overlay mode the first time and has a Dock icon
(see [contrib/README.md](contrib/README.md)).

### Private mode

Turn on private mode before you type a password or share your screen:

```sh
zsaview private on       # also: off, toggle; or "Private mode" in the menu bar menu
```

While it is on, key presses are not highlighted, counted or sent to `zsaview watch`, and the header shows
"(private)".
The active layer is still shown. With `--overlay-fade`, typing doesn't bring the overlay back.
It works with `--headless` too, and is always off when zsaview starts.

It hides what zsaview shows and shares, and is not a protection against malware: other programs can turn it off,
or read the keyboard directly.

### Heatmap

zsaview can record how often you press each key and show it on the keys. Labels stay as they are. Recording and
showing are separate, and both are off by default:

```jsonc
{
  "heatmap-enable": true,     // record key presses
  "heatmap-visible": false,   // show it on the keys
  "heatmap-style": "fill",
  "heatmap-scale": "sqrt",
  "heatmap": [                // optional: where the totals are
    "~/Documents/zsaview/this-mac.json",
    "~/Documents/zsaview/old-mac.json"
  ]
}
```

New presses are added to the **first** file, which is created if needed. The others are only read, and all of them
are added up. When you change machines, list the old machine's file after the new one's. Two machines should not
have the same first file if the folder is synced. Without `heatmap`, the file is
`~/Library/Application Support/zsaview/heatmap.json`. On the command line, separate files with `:`.

```sh
zsaview heatmap show          # also: hide, toggle; or "Heatmap" in the menu bar menu
zsaview heatmap style=bar scale=log
zsaview heatmap               # totals, most used first
zsaview heatmap | jq -r '.keys[:10][] | "\(.presses)  \(.percent)%  layer \(.layer)  \(.tap)"'
```

| `--heatmap-style` | |
|---|---|
| `fill` (default) | tints the whole key, from its normal colour to the theme's `heat` colour |
| `bar` | draws a bar at the bottom of the key, longer for more used keys. The key keeps its colours |

| `--heatmap-scale` | |
|---|---|
| `sqrt` (default) | the best general view: busy keys stand out, but don't hide the others |
| `linear` | true proportions; often only the busiest keys are visible |
| `log` | brings out rarely used keys, to find those you never use |
| `rank` | orders the keys by use and spreads them evenly, whatever the difference between them |

All scales are relative to the layer being shown.

- Files hold only totals per layout, month, layer and key, never the order or time of key presses.
- Key presses in [private mode](#private-mode) and with `--sim` are not recorded.
- The file is saved every 5 minutes and on exit. A file that zsaview can't read is never overwritten; the problem
  is shown in the menu bar menu.
- The keyboard doesn't report whether a key was tapped or held, so both count the same.

### Narrower window

`--split-gap N` sets the space between the two halves, in key widths, from `0` to `8`. The default, `4`,
matches a keyboard with its halves apart. `0` puts the halves together and makes the keyboard a quarter
narrower; below `2`, the thumb keys move back under their own half so they don't overlap. It works in window
and overlay mode, as a config key (`"split-gap": 1`), and on a running instance:

```sh
zsaview set-gap 0        # also in the menu bar icon under "Split gap"
```

A running window or overlay resizes with the gap and keeps its key size. In window mode, you can also drag
the window smaller than the keys' usual size; labels that no longer fit are shortened, and the layer
buttons scroll.

### Fonts

`--font` sets the font of the key labels, layer name and layer buttons. It takes the family name of an
installed font or a `.ttf`, `.otf` or `.ttc` file. It works in window and overlay mode, as a config key
(`"font": "JetBrains Mono"`), and on a running instance:

```sh
zsaview set-font "Hack Nerd Font"
zsaview set-font ~/Library/Fonts/MyFont-Medium.ttf
zsaview set-font default                    # back to the built-in font
```

A family name uses its Regular and Bold faces. A file is used for both, and a `.ttc` file provides its first
face. Characters the font lacks come from the built-in fonts, and the window's status line stays monospace.

### Key labels

Set the size and weight of the key labels in the config file, or with the flags of the same name:

```jsonc
{
  "tap-size": 0.34,         // main labels, 0.1 to 0.6
  "tap-weight": "bold",     // or "normal"
  "hold-size": 0.24,        // hold and double-tap labels, 0.05 to 0.4
  "hold-weight": "normal"
}
```

Sizes are fractions of the key size; most themes use `0.3` and `0.17`. Labels too wide for the key are still made
smaller. These settings apply to every theme, in place of its `tap_size`, `hold_size`, `bold_tap` and `bold_hold`.
Leave one out to keep the theme's. If the two sizes add up to more than about `0.6`, hold labels can touch the heatmap
bar.

Bold needs a font family with a bold face, or the built-in font. If `font` is a file, both weights look the same.

### Key icons

Some keys show an icon instead of their name: Space, Tab, Enter, Bksp, Esc, Shift, Ctrl, Opt, Cmd, Meh (⌃⌥⇧) and
Hyper (⌃⌥⇧⌘). The icons need a [Nerd Font](https://www.nerdfonts.com) set with `--font`; with other fonts, all keys
keep their name. `--key-icons=false`, or `"key-icons": false` in the config file, shows names on every key.
To switch while zsaview runs, use **Key icons** in the menu bar menu; your own icons are kept.

To change icons or add them to other keys, set `key-icons` to an object in the config file:

```jsonc
{
  "key-icons": {
    "Tab": "⇥",
    "PgUp": "⇞",
    "Hyper": "✦",
    "Mission control": "MCtl",   // any text works, e.g. to shorten long names
    "Esc": ""      // keep the name
  }
}
```

- The names are the `tap` and `hold` labels printed by `zsaview keys`, in upper or lower case. Combinations such as
  `Cmd+C` work too, but have no icon by default.
- Keys that aren't listed keep their default icon. `--key-icons=false` on the command line turns all icons off.
- Your own icons can be any text. Ordinary symbols such as `⇥` work with every font; for a Nerd Font icon that the
  font lacks, the key keeps its name.
- Custom labels set in Oryx are never replaced, and commands such as `zsaview keys` always print names.

### Themes

`--theme` takes a built-in preset (`dark`, the default, `light`, `nord`, `kanagawa`, `tokyonight` or `contrast`) or a
JSON file. `kanagawa` and `tokyonight` use the colours of [kanagawa.nvim](https://github.com/rebelot/kanagawa.nvim)
(wave) and [tokyonight.nvim](https://github.com/folke/tokyonight.nvim) (night).

A theme file only needs the fields it changes. Everything else comes from the preset named in `extends`,
which defaults to `dark`. Comments and trailing commas are allowed, as in the config file. Unknown fields and
out-of-range values are rejected: in a theme, a typo would otherwise silently keep the preset's value.

```sh
zsaview themes                          # list presets
zsaview theme nord > my-theme.json      # start from a full preset
./zsaview --theme my-theme.json
zsaview set-theme my-theme.json         # apply or reload on the running instance (window or overlay)
```

```json
{
  "extends": "nord",
  "key_border": "#88c0d0",
  "key_border_width": 2,
  "key_radius": 0,
  "key_gap": 0,
  "key_pressed": "#bf616a",
  "bold_tap": true
}
```

| Field | Meaning |
|---|---|
| `background` | window background; in overlay mode, the backdrop behind the keys (opacity is multiplied by `--overlay-bg`) |
| `text`, `text_dim`, `hold_text` | tap labels and layer name; transparent keys and subtitles; hold and double-tap labels |
| `key`, `key_layer`, `key_pressed`, `text_pressed` | key fill; layer-switch key fill; held key fill; labels on held keys |
| `key_modifier`, `key_dual`, `key_macro`, `key_lighting`, `key_custom` | fill by [type of key](#key-colours): modifiers; keys that do more than one thing; macros; RGB lighting; custom labels |
| `key_types` | use the five colours above (default `true`); `false` fills those keys with `key` |
| `heat` | heatmap colour of the most used key |
| `key_border`, `key_pressed_border`, `key_border_width` | key outline colours and width in pixels (`0` = no border) |
| `key_radius`, `key_gap` | corner radius (0–0.5 of key size) and gap between keys (0–0.4 of a key unit) |
| `tap_size`, `hold_size` | heights of the tap labels and of the hold and double-tap labels, as a fraction of key size |
| `bold_tap`, `bold_hold` | bold tap labels; bold hold and double-tap labels. The [key label settings](#key-labels) override these four |
| `key_glow` | show each key's Oryx glow colour as a small strip |
| `layer_palette` | fallback colours for `--layer-swatch palette`; `--layer-colors` still overrides them |

Colours are `#rrggbb`, `#rrggbbaa`, `#rgb` or `transparent`. Light backgrounds switch Fyne's buttons and
labels to their light variant automatically.

#### Key colours

Keys are coloured by type, like "Color keys by type" in ZSA's Keymapp:

| Type | Keys |
|---|---|
| modifier | Shift, Ctrl, Opt, Cmd, Meh, Hyper and one-shot modifiers, on their own |
| dual | keys with a second function when held or tapped twice, including switching layers |
| macro | macros without a second function |
| lighting | keys that control the keyboard's RGB lights (not screen brightness) |
| custom | other keys with a custom label set in Oryx |

The small label under a dual key's name is what it does when held, or when tapped twice if it does nothing on hold.
Double taps are marked with `²`: `)²` types `)` when tapped twice. `zsaview keys` lists both, without the mark.

A key with a custom label that is also of another type gets that type's colour. Keys that only switch layers use
`key_layer`. Transparent keys aren't coloured by type, nor are combinations such as `Cmd+C` without a custom label.

To turn the colours off, use a theme such as `{ "extends": "dark", "key_types": false }`; all keys that switch
layers then use `key_layer`. To turn off one of them, set it to the same colour as `key`.

## Configuration file

At startup zsaview reads `~/.config/zsaview/config.json`, or `$XDG_CONFIG_HOME/zsaview/config.json` when
`XDG_CONFIG_HOME` is set. Use `--config PATH` to read a different file instead. A missing default file is
ignored, but a missing `--config` file is an error.

The keys are the `run` flag names without dashes. Values are strings, numbers or booleans, and `heatmap` also
takes a list. `theme` and `key-icons` can also be objects. Durations are strings such as `"3s"`. The file is JSON
with comments: `//` and `/* */` comments and trailing commas are allowed.

```jsonc
{
  // HUD in the top-right corner, keys only
  "overlay": true,
  "overlay-pos": "top-right",
  "overlay-scale": 0.7,
  "overlay-fade": "4s",
  "overlay-name": false,
  "layer-swatch": "oryx",
  "layout": "https://configure.zsa.io/voyager/layouts/Q5rEz/latest/0",
  "theme": { "extends": "nord", "key_border_width": 2 }, /* inline theme */
}
```

- **Precedence:** command-line flags override [saved changes](#saved-changes), which override the config file,
  which overrides the built-in defaults.
  For example, `zsaview --overlay=false` opens the normal window even with the config above.
  `zsaview.app` starts as the overlay whatever the config file says, until you switch modes.
- **`theme`:** a preset name, a path to a theme file, or an inline theme object as shown.
- **Relative paths** in `theme`, `font`, `layout-file`, `heatmap` and `socket` are resolved against the config file's
  directory, and `~` is expanded.
- **`socket`:** query commands such as `zsaview status` also read it, so they find the running instance.
  `$ZSAVIEW_SOCKET` takes priority over the file.
- **Validation:** unknown keys only print a warning (`zsaview: warning: … ignoring unknown setting "cl"`),
  so a typo or an outdated key doesn't stop the app. Invalid values for known settings are still errors,
  and syntax errors report `file:line:column`.
- **Inspecting:** `zsaview config` shows which file is used, the settings it contains and any unknown-key
  warnings, so you can check a config without starting the app.

### Saved changes

Changes made while zsaview runs, from the menu bar or with `mode`, `set-theme`, `set-font`, `set-gap`, `set-overlay`
and `heatmap`, are kept for the next start. They go in `state.json` next to the config file (`NAME.state.json`
for `--config NAME.json`); the config file itself is never modified.

A saved change also wins over a later edit of the same setting in the config file. To go back to the config file,
choose **Reset to config** in the menu bar menu or run `zsaview reset`. `zsaview config` lists the saved changes.
If they no longer work, for example because a theme file was deleted, zsaview warns and starts without them.

## Query from the shell

```sh
zsaview status                     # device, layout, active layer, pressed keys, stats
zsaview layer | jq -r .title       # active layer name
zsaview keys | jq -r '.keys[] | "\(.index) \(.tap) \(.hold // "")"'
zsaview keys 1                     # keys of layer 1 (transparent keys resolved)
zsaview pressed
zsaview watch | jq -c 'select(.type=="layer")'   # stream events
zsaview set-layer 2                # move the keyboard to layer 2
zsaview reload                     # re-fetch the layout from Oryx; fails if the download does
zsaview show | hide | toggle       # window/overlay visibility
zsaview mode window | overlay | toggle   # switch without restarting
zsaview private on | off | toggle  # ignore key presses (passwords, screen sharing)
zsaview set-overlay pos=top-right scale=0.7 fade=3s
zsaview set-gap 1                  # space between the halves (0-8)
zsaview set-font "Menlo"           # label font (family, file or "default")
zsaview reset                      # forget saved changes, back to the config file
zsaview quit                       # stop the running instance (window, overlay or --headless)
zsaview devices                    # list ZSA HID interfaces
zsaview inject tap 13              # --sim only: tap key 13 (also: keydown/keyup K, layer N)
```

The socket is `$ZSAVIEW_SOCKET`, then the config file's `socket`, then `zsaview.sock` in `$TMPDIR`,
else in `$XDG_RUNTIME_DIR`, else in zsaview's cache folder. Only your user can connect to it.
Every command accepts `--socket PATH` and `--config PATH`.

Key indices are Oryx order (`k00`–`k51`): left half rows top to bottom, then left thumbs (24, 25),
right half rows, then right thumbs (50, 51).

### Shell completion (zsh)

`zsaview completion zsh` prints a completion script for subcommands, flags, theme names and the
fixed values of flags such as `--heatmap-style`. Add this to `~/.zshrc`, after `compinit`:

```sh
source <(zsaview completion zsh)
```

Or write it once to a directory on your `$fpath`, and zsh loads it on demand:

```sh
zsaview completion zsh > "${fpath[1]}/_zsaview"
```

Restart the shell, or run `exec zsh`, for it to take effect.

## Layout

```
main.go                  CLI entry (run + client commands)
internal/config          config file (JSON with comments) → run flags
internal/jsonc           comments / trailing commas → standard JSON, line:col errors
internal/oryx            protocol encode/decode + hidapi cgo binding
internal/device          USB session (pairing, reconnect) and simulator
internal/keyboard        Voyager matrix → physical geometry
internal/layout          Oryx GraphQL fetch/cache, keycode labels
internal/heatmap         key press totals in files
internal/atomicfile      crash-safe file replacement
internal/state           thread-safe store + event subscriptions
internal/ipc             Unix-socket JSON server/client
internal/gui             Fyne window
```
