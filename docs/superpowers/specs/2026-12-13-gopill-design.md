# gopill — design

Date: 2026-12-13 · Status: approved 2026-12-13

## Intent

A small Linux utility, written in Go to practise systems programming (D-Bus, X11 protocol,
cgo, goroutines, file watching). Loosely inspired by [Pebbly](https://github.com/nixesty/pebbly)
(a Windows taskbar "pill" showing live activities), but only a few of its ideas:

- what media is playing, with controls;
- a brief pop-up when something is copied or a screenshot is taken.

The pill lives hidden at the top centre of the screen and appears when the mouse reaches it.

## Goals

1. **Now playing card.** Hovering the top-centre edge expands a card: cover art, title, artist,
   progress bar with elapsed/total time, and previous / play-pause / next buttons. Works with any
   MPRIS player; Spotify (snap, installed) is the main one and needs nothing beyond MPRIS.
2. **Copy pop-up.** When text or an image is copied, a small pill drops down showing a preview
   (first line(s) of text, or an image thumbnail), then hides again. No history is kept.
3. **Screenshot pop-up.** When a screenshot is taken, the pill drops down with a thumbnail.
4. **Track-change pop-up.** When the playing track changes, the pill drops down briefly with the
   new title/artist (my call, Pebbly-like).
5. **Hidden by default.** Nothing visible on screen at rest; an invisible hover strip at the top
   centre opens the card; leaving it closes it. Expand/collapse animates (~180 ms, ease-out).

## Non-goals (for now)

- Clipboard history.
- Spotify Web API (like/queue/playlists/devices). MPRIS only. Note: Spotify's Linux client ignores
  some MPRIS controls (shuffle, loop, volume) — those are out of scope.
- Native Wayland window, multi-monitor, settings UI, autostart/packaging polish, other Pebbly
  activities (weather, timers, lyrics…).

## Anti-goals

- Polling loops that burn CPU while idle. Everything is event-driven (D-Bus signals, X events,
  inotify); the only timers are animation frames and pop-up timeouts.
- Stealing keyboard focus, or blocking clicks outside the visible pill/card.
- Pulling in heavy dependencies for what a few lines of stdlib or X protocol do.

## Constraints (verified by a spike on the target machine)

Target: Ubuntu 26.04, GNOME Shell 50.1 on Wayland, single 1920×1080 screen, dash-to-panel at the
bottom (top edge is free). Go 1.27.

GNOME's Wayland compositor offers apps no always-on-top / positioning (no layer-shell) and no
background clipboard access, so the app is an **X11 client running under XWayland**. The spike
proved all of the following work:

| Need | How (proven) |
| --- | --- |
| Window on top, out of taskbar/Alt+Tab, positioned | Set `_NET_WM_WINDOW_TYPE_DOCK` + `_NET_WM_STATE` {ABOVE, STICKY, SKIP_TASKBAR, SKIP_PAGER}, unmap/map so mutter re-reads them, then `ConfigureWindow` to x=(screenW−winW)/2, y=0. |
| Smooth rounded corners, invisible hidden state | **Patched Gio** (see below): ARGB 32-bit window + transparent clear. Gio draws an anti-aliased rounded rect with alpha. |
| Clicks outside the pill fall through | X Shape extension, **input** region only (`SkInput`) = current pill/card rect. |
| Hover in/out | Gio's X11 backend never selects `LeaveWindowMask`, so Gio's own hover breaks when the card fills the window. Select `EnterWindow/LeaveWindow` on the window from a separate `xgb` connection (per-client event masks) and drive state from `EnterNotify`/`LeaveNotify` (ignore `Detail == Inferior`). |
| Gio starts at all | Gio's EGL crashes in `eglGetDisplay` unless `EGL_PLATFORM=x11` (EGL misdetects the Xlib display as Wayland because `WAYLAND_DISPLAY` is set). The app sets it via `os.Setenv` before Gio initialises. Build with `-tags nowayland`. |
| Animation | Per-frame lerp of the pill rect, input shape updated each frame: smooth on this machine. |

### Gio patch

Gio v0.10.3 has no option for transparent windows. Two edits (~15 lines), plus a third
(final review, 2026-12-13) so `Invalidate` from other goroutines is never dropped:

- `app/os_x11.go` window creation: `XMatchVisualInfo(depth 32, TrueColor)`; if found, create the
  window with that visual, its own `XCreateColormap`, `border_pixel = 0`, `CWColormap|CWBorderPixel`.
  Falls back to the default visual otherwise.
- `app/window.go` `frame()`: clear to transparent on Linux (was opaque white).
- `app/window.go` `nextEvent`: re-arm `mayInvalidate` when a FrameEvent is handed out.

No EGL change needed (Gio already asks for 8-bit alpha on Mesa).

**Where the patch lives (owner's decision):** a copy of Gio v0.10.3 inside this repo at
`third_party/gio/`, wired with `replace gioui.org => ./third_party/gio` in `go.mod`. Each patched
spot is marked with a `gopill patch:` comment so it can be re-applied on a Gio upgrade. Gio is
Unlicense OR MIT, so keeping its LICENSE file alongside is enough.

## Approaches considered

| | Approach | Trade-off | Verdict |
| --- | --- | --- | --- |
| A | All Go: Gio UI in an XWayland window, window management via `xgb` | Everything in Go, real systems work; sits beside GNOME rather than inside it; needs a small Gio patch for transparency | **Chosen** |
| B | Go service + GNOME Shell extension (JS) for the pill | Native look and true Wayland; UI not in Go, shell reloads to iterate | Rejected: defeats the Go-practice goal |
| C | GTK4 native Wayland | Can't be kept on top or positioned on GNOME | Ruled out |

Within A, UI toolkit: Gio (chosen; custom shapes/animation) over Fyne (widget-heavy, stiff motion)
and raw X11 drawing (weeks of plumbing).

## Behaviour

States of the window (one window, fixed size = largest card; input shape + drawn rect change):

```txt
          hover strip entered                     leave card
 Hidden ────────────────────────▶ Card ──────────────────────▶ Hidden
   │  ▲
   │  │ timeout (~3 s, paused while hovered)
   ▼  │
 Peek(copy | screenshot | track)
```

- **Hidden:** nothing drawn; input region = 220×2 px strip at top centre.
- **Card:** now-playing card (art, title, artist, progress, ⏮ ⏯ ⏭). If no player is running, the
  card says "Nothing playing".
- **Peek:** a pill (~320×56) drops down with the event's preview (+ **Open** button when
  applicable), stays ~3 s, then hides. Mouse
  over the peek pauses the timer so **Open** can be clicked; leaving restarts the 3 s. The card
  opens only from Hidden. A new event during a peek replaces it and restarts the timer. While the
  card is open, events don't peek (track change is already visible in the card; copy/screenshot
  peeks are dropped).

### Sketch

```txt
hidden:      (nothing)                    ← 2 px invisible hover strip

peek:        ( [thumb]  Screenshot saved      [Open] )

card:        ┌────────────────────────────────┐
             │ [art]  Song title         ⏮ ⏯ ⏭ │
             │        Artist                   │
             │ ──────●────────────  1:23 / 3:40 │
             └────────────────────────────────┘
```

## Open

The copy and screenshot peeks show an **Open** button when there is something to open. Clicking it
opens the target with the user's default app and hides the peek. Hovering the peek to reach the
button keeps it open (see Peek above).

| Peek | Open target | Button shown? |
| --- | --- | --- |
| Screenshot | the screenshot file | always |
| Copied image | PNG written to `$XDG_CACHE_HOME/gopill/clip-<sha256>.png`, then opened | always |
| Copied text = `http://` / `https://` URL | the URL (browser) | yes |
| Copied text = existing file/dir (`file://` URI or absolute path) | that path | yes, unless it is executable or a `.desktop` file |
| Any other text | — | no |

Safety: launched with `exec.Command("xdg-open", target)` — never a shell; target must begin with
`/` or `http(s)://` (no option injection); child is reaped in a goroutine. The child's environment
drops `EGL_PLATFORM` (set only for our own Gio window). Cached clipboard PNGs: keep the latest 5.

## Components

One binary, one process. Event sources run in goroutines and send typed events on a channel to
the UI loop, which owns all state and calls `w.Invalidate()`.

1. **window (X11)** — `xgb`: dock type/state, position, input shape, Enter/Leave events.
   (Spike code is the reference.)
2. **media (MPRIS)** — `github.com/godbus/dbus/v5` on the session bus.
   - Discover `org.mpris.MediaPlayer2.*` names; follow `NameOwnerChanged` for players appearing /
     vanishing.
   - Subscribe to `PropertiesChanged` on `/org/mpris/MediaPlayer2` (`Metadata`, `PlaybackStatus`)
     and the `Seeked` signal.
   - `Position` is not signalled: keep (position, rate, timestamp) and extrapolate while playing.
   - Active player: the one playing; else the most recently active. Ignore `mpris-proxy` style
     entries with no metadata.
   - Controls: `Previous`, `PlayPause`, `Next` method calls; clicking the progress bar seeks
     (`SetPosition`, owner request 2026-12-13).
   - Art: `mpris:artUrl` — `file://` read from disk; `https://` (Spotify: `i.scdn.co`) fetched with
     `net/http`, cached in memory for the current track only.
3. **clipboard** — `xgb` + XFixes: `SelectSelectionInput` on `CLIPBOARD` for owner-change events,
   then `ConvertSelection` to read `UTF8_STRING` or `image/png` (TARGETS first to pick). Pure Go,
   no cgo, no polling. (`golang.design/x/clipboard` was considered; its Linux watch polls.)
   Large transfers (`INCR`) must be handled for images.
   **Secrets:** if TARGETS contains `x-kde-passwordManagerHint` (set by KeePassXC and other
   password managers), read nothing and show no peek at all.
4. **screenshots** — inotify (`golang.org/x/sys/unix`) on the user's Pictures dir + `Screenshots`
   (resolved from `~/.config/user-dirs.dirs`, fallback `~/Pictures/Screenshots`), `IN_CLOSE_WRITE`
   on `*.png`. GNOME's screenshot UI both saves a file and copies the image. Rule: a clipboard image
   shows a copy peek immediately; if a new screenshot file arrives within ~1 s of it (either order),
   the peek becomes / stays a screenshot peek — one pop-up, not two. A clipboard-only image (no
   file) is just a copied image.
5. **ui** — Gio: state machine above, animation, drawing, button hit-testing (Gio pointer events
   work for clicks inside the window; only window-level Enter/Leave comes from X).

## Risks to check early

- **Clipboard ownership events under XWayland:** mutter bridges the Wayland clipboard to X
  selections, but whether an X client gets `XFixesSelectionNotify` when a *Wayland-native* app
  copies must be verified first thing in the clipboard milestone. **Owner's decision:** if the
  events don't fire, fall back to light polling — query the `CLIPBOARD` owner (`GetSelectionOwner`)
  about every 500 ms and read content only when the owner changed. This is the one documented
  exception to the no-polling anti-goal.
- **Gio patch upkeep:** pinned to v0.10.3; upgrading Gio means re-applying two edits.

## Decided by owner

- All-Go approach A, Gio UI, XWayland.
- Features: media (MPRIS only, Spotify via MPRIS), copy pop-up without history, screenshot pop-up.
- Hidden until hover at top centre; animation; smooth corners via patched Gio.
- Name/repo: `gopill`, github.com/AhmedAlaa27/gopill.
- Gio patch lives in-repo at `third_party/gio/`.
- Clipboard fallback: light owner polling (~500 ms) if XFixes events don't arrive.

## My calls (correct any)

- Peek also fires on **track change** (Pebbly-like), not just copy/screenshot.
- Copies marked `x-kde-passwordManagerHint` are ignored entirely (no peek, content never read).
- Screenshot file + clipboard image within ~1 s = one screenshot peek.
- Peek timeout 3 s; hover strip 220×2 px; card ~360×160; colours from the spike.
- Clipboard via `xgb`/XFixes instead of `golang.design/x/clipboard` (event-driven, no cgo).
- Copy/screenshot peek has an **Open** button (owner asked for it; no drag in v1). See "Open".
- Run manually / via a systemd user unit; no installer.

## Left to the builder

Package layout, exact sizes/colours/fonts, art scaling, text truncation rules, error handling
details (e.g. bus disconnect → retry), test strategy for the event sources (fake D-Bus / X events
where cheap).
