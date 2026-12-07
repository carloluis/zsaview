# Run zsaview at login (macOS)

`com.carloluis.zsaview.plist` is a LaunchAgent that starts `zsaview --overlay` at login. Put overlay settings in `~/.config/zsaview/config.json`, or change them live with `zsaview set-overlay`.

Install (from the repo root):

```sh
mkdir -p ~/.local/bin ~/Library/Logs
go build -o ~/.local/bin/zsaview .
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
