# gopill: settings

Date: 2026-12-14 · Status: approved 2026-12-14

## Intent

Let the owner turn features on and off and choose where the pill sits, from a window instead of by
editing code. This reverses "no settings UI" in the v1 spec, which was a non-goal "for now".

Built in two steps, each usable alone:

1. A config file that gopill reads, with the feature switches and the position.
2. A settings window that edits that file.

## Goals

```
 gopill settings
 ───────────────────────────────────────────
 Features
   Now playing                         [on ]
   Clock when nothing plays            [on ]
   Battery and charger                 [on ]
   Bluetooth devices                   [on ]
   Screenshots                         [on ]
   Copied text and images              [on ]
   "Copy text" button on images        [on ]

 Position
   Top       ( ) left   (•) centre   ( ) right
   Bottom    ( ) left   ( ) centre   ( ) right
   Sideways        ───●───────   0 px
   From the edge   ●──────────   0 px

                                      [ Save ]
```

- **Off means not running.** With copies off, the clipboard is never read. With screenshots off, the
  folder is not watched, unless copies are on: GNOME copies every screenshot, so the folder then
  tells which copied images to leave out (owner's decision after the review). Battery and Bluetooth share one watcher: it stops only when both are off.
- **Six positions plus two offsets.** At the bottom, the pill and card open upward.
- **Save applies at once.** The running pill notices the file change and restarts itself.
- **Opens from** the app menu ("gopill settings"), a right-click on the pill, or `gopill -settings`.
- **No config file = today's behaviour**, except that with two monitors the pill centres on the
  primary one.

## Non-goals

- Dragging the pill, or choosing a monitor.
- Following a monitor that is plugged in or out while the pill runs; as today, that needs a restart.
- Settings for colours, sizes, timings or battery thresholds.
- A tray icon.

## Anti-goals

- Polling the config file.
- A broken config file stopping the pill from starting.
- A new dependency. Gio already has switches, radio buttons and sliders.

## Config file

`~/.config/gopill/config.json` (or under `$XDG_CONFIG_HOME`):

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

- A missing field takes its default. An unknown position or an offset out of range does too, and is
  logged.
- Invalid JSON at start: log it and use the defaults. Invalid JSON while running: log it and keep
  the current settings. Neither rewrites the file.
- The settings window writes a temporary file and renames it, so the pill never reads half a file.

## Approaches

| | Approach | Trade-off | Verdict |
| --- | --- | --- | --- |
| A | Config file plus `gopill -settings`; the pill restarts when the file changes | Small, can be edited by hand; brief flicker on Save | **Chosen** |
| B | Same file, but start and stop each feature live | No flicker; needs stop logic for every watcher and a window that can move and resize | Rejected |
| C | Settings inside the pill's own card | No second window; cramped, and closes when the pointer leaves | Rejected |

## Calls made while writing this down

- **Positions are on the primary monitor**, read when the pill starts. Today the pill centres over
  all monitors together, which with two side by side is the seam between them. The owner sometimes
  connects a second one.
- **Left and right** keep the same small gap to the screen edge as the top does. Panels are not
  avoided automatically: the owner's hides itself, so the desktop reports no space taken by it.
- **Bottom overlaps the owner's panel**, which is 38 px high and slides in from the bottom edge.
  Reaching for the pill there will probably bring up the panel too. A "from the edge" offset of
  about 40 px lifts the pill clear of it. The owner accepts the overlap for now.
- **Sideways offset** moves away from the chosen side. From centre, positive is right and negative
  is left. The pill always stays on screen.
- **"From the edge"** (0 to 200 px) moves the pill and card only. The invisible strip that opens it
  stays at the edge, where it is easy to hit.
- **Clock off and nothing playing:** hovering shows nothing. Pop-ups still appear.
- **Now playing off** removes the card and the new-track pop-up together.
- **Battery off** also silences "Battery critical".
- **Changes apply on Save**, not while a slider moves, since each one restarts the pill. A restart
  drops any pop-up on screen, including a waiting "Battery critical".

## Added after first use (2026-12-14)

- **Middle of the left and right edges**, at the owner's request: `middle-left` and `middle-right`.
  The hover strip is upright there and the pill opens inwards. `offsetX` then moves it up (negative)
  or down, at most 500 px, and `offsetY` is still the distance from the edge. Switching between a
  side and the top or bottom sets `offsetX` back to 0, since it changes direction.
- **One settings window.** Opening settings again brings the open window to the front.

## Left to the builder

Names, package layout, exact look of the settings window, how the file is watched, and how the
pill restarts itself.

## Done when

- Tests cover config loading (missing, partial, invalid) and the pill's place and growth direction
  for all six positions with offsets, including a primary monitor that isn't at 0,0.
- Seen on the owner's desktop: each position, each switch off, Save applying, right-click opening
  the window, and no config file looking the same as before.
