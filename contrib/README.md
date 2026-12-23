# Run zsaview at login (macOS)

`com.carloluis.zsaview.plist` is a LaunchAgent that starts `zsaview --overlay` at login. Put overlay settings in `~/.config/zsaview/config.json`, or change them live with `zsaview set-overlay`.

Install (from the repo root):

```sh
mkdir -p ~/Library/Logs
make install    # ~/.local/bin/zsaview
cp contrib/com.carloluis.zsaview.plist ~/Library/LaunchAgents/
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/com.carloluis.zsaview.plist
```

Uninstall:

```sh
launchctl bootout gui/$(id -u)/com.carloluis.zsaview
rm ~/Library/LaunchAgents/com.carloluis.zsaview.plist
```

Notes:

- `zsaview quit` stays quit; a crash restarts it. Logs: `~/Library/Logs/zsaview.log`.
- The plist hardcodes `/Users/carloluis.perez`; edit the paths for another user.
- macOS ties the Input Monitoring/HID grant to the binary path. Grant it to `~/.local/bin/zsaview` on first run, and expect to re-grant after a rebuild.

## App bundle and menu bar icon

`make app` builds `build/zsaview.app`, which runs `zsaview --overlay` with a menu bar icon and a Dock icon (from `assets/AppIcon.svg`). Copy it to `~/Applications` and add it under System Settings > General > Login Items instead of using the LaunchAgent.

macOS doesn't draw the overlay over full-screen apps while the app has a Dock icon. To get that back, and drop the Dock and Cmd-Tab entry, set `"dock": false` in `~/.config/zsaview/config.json`.

- The menu bar icon shows the current layer number on the layer colour. Its menu switches theme, sets the split gap, toggles the overlay and changes position, scale, backdrop, auto-hide, follow, name and colour, and quits. Disable it with `--tray=false`.
- If the icon is missing on a notched or crowded menu bar, check the overflow chevron or your menu bar manager.
- Signing is ad-hoc by default. Set `SIGN_IDENTITY` to a stable (even self-signed) certificate to keep the Input Monitoring grant across rebuilds: `SIGN_IDENTITY="My Cert" make app`.
