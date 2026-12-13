# gopill: Pebbly look

Date: 2026-12-13 · Status: approved 2026-12-13 · Task 9 of the v1 plan

## Intent

Make the card and peeks look and move like [Pebbly](https://github.com/nixesty/pebbly). The owner
asked for a design close to Pebbly. "More gamified" was raised and parked for now.

Pebbly is GPL-3.0: match the look from its screenshots, copy no code or assets.

## Goals

- Tall now-playing card led by the cover art, tinted with the cover's colour.
- Slim one-line peeks, each event with its own colour.
- See-through background (owner request 2026-12-13): the desktop shows faintly behind card and peeks.
- One soft spring for opening and resizing. Content stays visible while closing.

## Non-goals

- Game mechanics or extra game effects (parked).
- Pin, lyrics, shuffle, repeat, device picker, page dots.
- New events, new states, or changes to timing rules, Open, or the event sources.
- Blurring the desktop behind the pill: GNOME does not offer it to X11 apps, so what shows through
  stays sharp.

## Anti-goals

- Redrawing while hidden. Continuous animation runs only while something is on screen.
- Unreadable text on bright covers, or over a white window.

## Approaches

| | Approach | Trade-off | Verdict |
| --- | --- | --- | --- |
| A | Full Pebbly card (340×350) on hover | Closest look, same behaviour; covers more of the window below | **Chosen by owner** |
| B | Compact card (~360×180) | Less in the way; loses the big cover | Rejected |
| C | Hover shows a pill, click opens the card | Most faithful; adds a state and changes behaviour | Possible later |

## Design

All sizes in dp. Drawn with Gio's own gradients, paths and clips. No new dependencies or assets.

### Placement

The card and peeks float 8 below the top edge with a soft shadow (stacked translucent rounded
rects). The window grows to about 388×390 to leave room for the gap, shadow and spring overshoot.
The input region covers the visible shape plus the gap above it, so moving down from the top edge
does not count as leaving. The shadow lets clicks through. The hidden hover strip stays 220×2 px.

### Transparency

Card and peek backgrounds are 80 % opaque. Cover, text, icons and buttons are drawn on top as
usual. 80 % is the most see-through value that keeps dim text above 4.5:1 with a white window
behind; it needs slightly darker tints and slightly brighter dim text than today.

### Card, 340×350, radius 30

    ┌──────────────────────────┐
    │ ░░░░░ cover art ░░░░░░░░ │  316×176, radius 22, inset 12, cropped to fill
    │ Song title               │  20 bold, over a dark fade at the bottom of the cover
    │ Artist                   │  14 dim
    ├──────────────────────────┤
    │ ● Spotify                │  player name from the bus name, dot with its initial
    │ ~~~~~~●────────────────  │  wave = played part, line = rest, round knob
    │ 1:23                3:34 │  12 dim
    │      (⏮)  (⏸)  (⏭)      │  50 round buttons, white icons, 16 apart
    └──────────────────────────┘

- **Background:** vertical gradient from a dark tint of the cover's average colour to near black.
  The tint is capped in brightness so white text keeps at least 4.5:1 contrast. No cover: neutral.
- **Wave:** takes a lighter version of the cover colour. Moves while playing, flattens when paused.
  Clicking the bar seeks as today.
- **Buttons:** lighter on hover, shrink slightly while pressed.
- **No track length** (ads, streams): the bar and times are not drawn.
- **No player:** a peek-sized "Nothing playing" pill instead of a large empty card.

### Peeks, 320×40, fully round

    ( ◉  Copied · first line of the text…      Open )

- 28 circle on the left, then bold title · dim detail on one line, cut with "…".
- A glow in the event colour on the left fades to black.

| Peek | Circle | Colour |
| --- | --- | --- |
| Track | cover, with three small moving bars beside it | from the cover |
| Copied text | copy icon | violet |
| Copied image | the image | blue |
| Screenshot | the screenshot (camera icon if it did not decode) | green |

**Open** becomes a small rounded button in the event colour. It appears in the same cases as today.

### Motion

- Open and resize: spring, about 350 ms, with barely visible overshoot.
- Close: about 220 ms, no overshoot. Content fades with the shape instead of vanishing first.
- An interrupted animation continues from its current shape, as today.

### Type

Noto Sans, falling back to the bundled Go font. Ubuntu Sans was considered, but it is a variable
font and Gio would draw it in one weight only, so there would be no bold.

## Files

- `internal/ui/view.go`: drawing.
- `internal/ui/model.go`: geometry, spring, input rect, previous phase for the closing fade.
- `main.go`: window size, font, passing the input rect to X, whether a player exists.
- `internal/ui/model_test.go`: `TestRectEndpoints` asserts the old sizes (peek 320×56 at y=0, card
  fills the window). Its expected values change with this design (approved by the owner
  2026-12-13). No other existing assertion changes.

## Checks

- New tests: input rect reaches the top edge, tint stays under the brightness cap, spring starts
  and ends exactly on its rects, player name from the bus name.
- vet, staticcheck, tests, build.
- On screen: each peek, card playing / paused / no length / no player, bright and dark covers, long
  and Arabic titles, hover from the top edge across the gap, CPU near zero while hidden.
- Done when the owner approves the look on screen.

## Builder's calls (correct any)

Floating 8 below the edge, fixed peek width, event colours, the small "Nothing playing" pill, Noto
Sans, wave flattening on pause.

## Left to the builder

Exact tint maths, shadow layers, wave amplitude and speed, spring constants, icon choice from the
Material set already in use.
