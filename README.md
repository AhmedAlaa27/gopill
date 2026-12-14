# gopill

A hidden pill at the top centre of the screen for GNOME, written in Go. Loosely inspired by
[Pebbly](https://github.com/nixesty/pebbly).

![gopill showing the player, then copying the text out of a screenshot](docs/demo.gif)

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

GNOME's own top bar covers the pill at the top of the screen. Pick another position in the settings,
or move the bar (for example with the dash-to-panel extension).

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
install -Dm644 deploy/gopill-settings.desktop ~/.local/share/applications/gopill-settings.desktop
systemctl --user daemon-reload
systemctl --user enable --now gopill
```

The service needs `DISPLAY` in the systemd user environment. GNOME sets it; if
`systemctl --user show-environment` doesn't list it, run
`systemctl --user import-environment DISPLAY`.

GNOME's clipboard-indicator extension is no longer needed for copy feedback and can be disabled.

## Settings

Right-click the pill, open **gopill settings** from the app menu, or run `gopill -settings`. Changes apply when you click
Save; that restarts the pill, so a pop-up on screen goes away.

The settings are in `~/.config/gopill/config.json`, which you can also edit by hand. Without the file everything is on and the pill sits at the top
centre of the primary monitor. Saving the file applies it at once; a file with a mistake in it is
ignored until it is fixed (see `journalctl --user -u gopill`).

```json
{
  "media": true,
  "clock": true,
  "battery": true,
  "bluetooth": true,
  "screenshots": true,
  "clipboard": true,
  "copyText": true,
  "position": "top-center",
  "offsetX": 0,
  "offsetY": 0
}
```

- A feature that is off doesn't run: with `clipboard` off, the clipboard is never read.
- GNOME also copies each screenshot. With `screenshots` off and `clipboard` on, gopill still watches
  the screenshot folder, only to keep those copies from popping up; it doesn't open the files.
- `clock` is the time shown on hover when nothing plays. `copyText` is the Copy text button.
- `position`: `top-left`, `top-center`, `top-right`, `middle-left`, `middle-right`, `bottom-left`,
  `bottom-center` or `bottom-right`. The middle ones are halfway down the side of the screen.
- `offsetX` moves the pill along its edge. From a corner: 0 to 1000 px inwards. From the centre:
  -1000 (left) to 1000 (right). From the middle of a side: -500 (up) to 500 (down).
- `offsetY` moves the pill 0 to 200 px away from its edge. The edge itself still opens it.
- After plugging a monitor in or out, restart gopill: `systemctl --user restart gopill`.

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
