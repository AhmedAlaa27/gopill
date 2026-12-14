# gopill

A hidden pill at the top centre of the screen for GNOME, written in Go. Loosely inspired by
[Pebbly](https://github.com/nixesty/pebbly).

- **Now playing:** hover the top-centre edge to open a card with cover art, title, artist and a
  progress bar (click it to seek), plus previous / play-pause / next. Works with any MPRIS player
  (Spotify included). With no player, it shows the time and date.
- **Pop-ups:** a small pill drops down for ~3 s when the track changes, when you copy text or an
  image, and when you take a screenshot. Hovering it keeps it open.
- **Battery and Bluetooth:** pop-ups for charger in and out, low battery, and Bluetooth devices
  connecting (with their battery level, if they report one) or disconnecting. Critical battery
  stays until you hover it or plug in. Phones are left out: they reconnect by themselves.
- **Open:** screenshots, copied images, copied URLs and copied paths to existing files get an
  Open button (default app via `xdg-open`). Scripts, executables and `.desktop` files never do.
- **Copy text:** screenshots and copied images get a Copy text button that puts the text in them
  on the clipboard. `tesseract` reads it locally, and only when you click.
- No clipboard history. Copies marked secret by password managers are never read.

Target: Ubuntu 26.04, GNOME on Wayland. gopill is an X11 client running under XWayland, because
GNOME offers Wayland apps no always-on-top windows and no background clipboard access.

## Build

```bash
sudo apt install libx11-xcb-dev libxkbcommon-x11-dev
go build -tags nowayland -o gopill .
```

Optional, for Copy text: `sudo apt install tesseract-ocr`, then restart gopill. Without it the
button is hidden. Extra language packs (such as `tesseract-ocr-deu`) are picked up automatically.

Tests: `go test -tags nowayland ./...`

## Install

```bash
install -Dm755 gopill ~/.local/bin/gopill
install -Dm644 deploy/gopill.service ~/.config/systemd/user/gopill.service
systemctl --user daemon-reload
systemctl --user enable --now gopill
```

The service needs `DISPLAY` in the systemd user environment. GNOME sets it; if
`systemctl --user show-environment` doesn't list it, run
`systemctl --user import-environment DISPLAY`.

GNOME's clipboard-indicator extension is no longer needed for copy feedback and can be disabled.

## Notes

- **Don't start it from VS Code's terminal.** Programs launched from VS Code carry the AppArmor
  label `vscode`, and snap Spotify's MPRIS policy only answers unconfined peers: the card stays
  empty. Run it from a normal terminal or the systemd service.
- **Patched Gio.** `third_party/gio` is Gio v0.10.3 with three edits: a 32-bit ARGB window and a
  transparent clear (smooth corners, invisible hidden state), and `Invalidate` re-armed per frame
  (events from other goroutines are never dropped). Each edit is marked `gopill patch:`;
  re-apply them when upgrading Gio.
- gopill sets `EGL_PLATFORM=x11` for itself (EGL otherwise misdetects the XWayland display and
  crashes); apps it opens don't inherit it.
