# Pebbly Look Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Redraw gopill's card and peeks in Pebbly's style, with spring motion and a proper closing fade.

**Architecture:** `ui.Model` keeps deciding phase and rect; it gains a spring, an opacity, the input rect and "is there a player". `ui.View` draws whatever `Model.Shown()` says at its final position, clipped to the animated rect. `main.go` only changes window size, font and wiring.

**Tech Stack:** Go 1.27, vendored Gio v0.10.3 (`third_party/gio`), Material icons already in `go.mod`.

**Spec:** [2026-12-13-pebbly-look-design.md](../specs/2026-12-13-pebbly-look-design.md)

## Global Constraints

- No new dependencies, assets or source files. Change only `internal/ui/view.go`, `internal/ui/model.go`, `main.go` and the two existing test files in `internal/ui`.
- Pebbly is GPL-3.0: do not open or copy its source.
- Phase rules, peek timing (3 s), merge rule, Open and event sources stay as they are.
- No frames requested while hidden.
- `TestRectEndpoints` is the only existing test that may change (owner approved 2026-12-13).
- Sizes are dp except the hover strip, 220×2 px. Build and test with `-tags nowayland`.
- Near black = `#131211`, text = existing `fgColor`, dim = `dimColor` with its alpha raised from 0xa0 to 0xc0.
- Card and peek backgrounds are drawn at alpha `bgA = 0xcc` (80 %).

## Review Focus

1. Hovering again while the card is closing: continues from the current shape and opacity, no flash (Task 1).
2. Player quits while the card is open: shrinks to the small pill and stays usable (Task 1).
3. White or very bright cover, or a white window behind the card: text stays readable (Task 2).
4. Cover image with empty bounds: neutral colours, no panic (Task 2).
5. Long song title in a track peek: the artist is still visible (Task 3).

## Visual check (used by Tasks 2 and 3)

Lives in the session scratchpad, never in the repo. A `render_test.go` there draws `View.Layout` with `gpu/headless` at 2x over a plain blue background and over a white one with black text lines and writes a PNG; `go test -overlay` places it in package `ui`. Already proven on this machine:

```bash
EGL_PLATFORM=surfaceless RENDER_OUT=<scratch>/out.png go test -tags nowayland -overlay <scratch>/overlay.json -run TestRender ./internal/ui
```

---

### Task 1: Geometry and motion

**Files:**
- Modify: `internal/ui/model.go`, `internal/ui/view.go` (only what is needed to draw today's content in the new rects), `main.go:28`, `main.go:193-201`
- Test: `internal/ui/model_test.go`

**Interfaces:**
- Produces:

```go
const (
    WinW, WinH   = unit.Dp(388), unit.Dp(390) // replaces cardW, cardH in main.go
    cardW, cardH = unit.Dp(340), unit.Dp(350)
    peekW, peekH = unit.Dp(320), unit.Dp(40)
    topGap       = unit.Dp(8)
    openFor      = 350 * time.Millisecond // replaces animFor
    closeFor     = 220 * time.Millisecond
)
func (m *Model) SetPlayer(on bool, now time.Time)                       // false: Card is peek-sized
func (m *Model) Shown() Phase                                           // phase to draw; the outgoing one while closing
func (m *Model) Opacity() float32                                       // 0 hidden .. 1 open, animated
func (m *Model) Input(win image.Point, dp func(unit.Dp) int) image.Rectangle // Rect extended up to y=0
func (m *Model) target(p Phase, win image.Point, dp func(unit.Dp) int) image.Rectangle // settled rect of p
func spring(t float32) float32                                          // t in [0,1] -> progress
```

- [ ] **Step 1: Branch and commit the docs**

```bash
git switch -c pebbly-look
git add docs/superpowers && git commit -m "docs: pebbly look design and plan"
```

- [ ] **Step 2: Update `TestRectEndpoints` and write the new tests**

In `TestRectEndpoints`: `win` becomes `image.Pt(388, 390)`, call `m.SetPlayer(true, at(0))` first. Expected rects: hidden `(84,0,304,2)`, card `(24,8,364,358)`, peek `(34,8,354,48)`. The old times assumed 180 ms: card is checked at 400 ms, leave and peek happen at 400 ms, mid-way at 450 ms, settled at 800 ms.

```go
func TestSpring(t *testing.T) {
	if spring(0) != 0 || spring(1) != 1 {
		t.Fatalf("ends: %v %v", spring(0), spring(1))
	}
	var top float32
	for i := 0; i <= 100; i++ {
		top = max(top, spring(float32(i)/100))
	}
	if top <= 1 || top > 1.03 {
		t.Fatalf("overshoot %v, want barely above 1", top)
	}
}

func TestInputReachesTopEdge(t *testing.T) {
	m := NewModel()
	m.SetPlayer(true, at(0))
	m.Hover(true, at(0))
	m.Tick(at(s))
	if r := m.Input(win, dp); r != image.Rect(24, 0, 364, 358) {
		t.Fatalf("input: %v", r)
	}
}

func TestNoPlayerCardIsSmall(t *testing.T) {
	m := NewModel()
	m.SetPlayer(true, at(0))
	m.Hover(true, at(0))
	m.Tick(at(s))
	m.Rect(win, dp)
	m.SetPlayer(false, at(s)) // player quits while the card is open
	m.Tick(at(s))
	if r := m.Rect(win, dp); r != image.Rect(24, 8, 364, 358) {
		t.Fatalf("must start from the card: %v", r)
	}
	m.Tick(at(2 * s))
	if r := m.Rect(win, dp); r != image.Rect(34, 8, 354, 48) {
		t.Fatalf("no player: %v", r)
	}
}

func TestClosingKeepsContentAndReopensSmoothly(t *testing.T) {
	m := NewModel()
	m.SetPlayer(true, at(0))
	m.Hover(true, at(0))
	m.Tick(at(s))
	m.Rect(win, dp)
	m.Hover(false, at(s))
	mid := at(s + 60*time.Millisecond)
	m.Tick(mid)
	r, a := m.Rect(win, dp), m.Opacity()
	if m.Shown() != Card || a <= 0 || a >= 1 {
		t.Fatalf("closing: shown %v opacity %v", m.Shown(), a)
	}
	m.Hover(true, mid)
	m.Tick(mid)
	if r2, a2 := m.Rect(win, dp), m.Opacity(); r2 != r || a2 != a {
		t.Fatalf("reopen jumped: %v->%v, %v->%v", r, r2, a, a2)
	}
	m.Hover(false, at(2*s))
	m.Tick(at(3 * s))
	if m.Shown() != Hidden || m.Opacity() != 0 {
		t.Fatalf("settled: shown %v opacity %v", m.Shown(), m.Opacity())
	}
}
```

- [ ] **Step 3: Run `go test -tags nowayland ./internal/ui`.** Expected: build failure, `SetPlayer` undefined.

- [ ] **Step 4: Implement in `model.go`**

`spring` is the damped spring `1 - e^(-ζωt)·(cos ω_d·t + ζω/ω_d·sin ω_d·t)` with ζ = 0.8, ω = 24 rad/s, t scaled by 0.35 s, and exactly 1 at t ≥ 1. Opening and resizing use it over `openFor`; a transition to `Hidden` keeps the existing ease-out cubic over `closeFor`. Opacity is interpolated with the same progress, clamped to [0,1], from the last returned value, the way `from`/`last` work for the rect. `Tick` reports animating for the duration of the current transition. `SetPlayer` starts a transition only when the value changes while the phase is `Card`.

- [ ] **Step 5: Wire it up**

`view.go`: use `m.Shown()` for the switch, `m.Opacity()` instead of the height-based fade, and place content at `m.target(m.Shown(), …)`. Return before drawing when opacity is 0. With no player the `Card` phase draws "Nothing playing" centred in its peek-sized target.
`main.go`: window size from `ui.WinW/WinH`; on `media.State` call `m.SetPlayer(ev.Player != "", e.Now)`; pass `m.Input(e.Size, gtx.Dp)` to `x.SetInput`.

- [ ] **Step 6: Run** `go vet -tags nowayland . ./internal/... && staticcheck -tags nowayland . ./internal/... && go build -tags nowayland -o /dev/null . && go test -tags nowayland ./...`. Expected: no warnings, all pass.

- [ ] **Step 7: Commit** `feat(ui): spring motion, floating layout, fade on close`

---

### Task 2: Card

**Files:**
- Modify: `internal/ui/view.go`, `main.go:55-56`
- Test: `internal/ui/view_test.go`

**Interfaces:**
- Consumes: `Model.Shown`, `Model.Opacity`, `Model.target` from Task 1.
- Produces:

```go
var nearBlack = color.NRGBA{R: 0x13, G: 0x12, B: 0x11, A: 0xff}
const bgA = 0xcc                                 // card and peek background opacity
const scrimA = 0xe6                              // cover fade strength behind title and artist
func average(img image.Image) color.NRGBA        // ~32×32 samples; nearBlack if nil or empty
func tint(c color.NRGBA) color.NRGBA             // darkened for backgrounds, opaque
func accent(c color.NRGBA) color.NRGBA           // lightened for the wave and bars
func over(bg, fg color.NRGBA) color.NRGBA        // fg alpha-composited on an opaque bg
func contrast(a, b color.NRGBA) float64          // WCAG ratio of two opaque colours
func playerName(bus string) string               // "org.mpris.MediaPlayer2.spotify" -> "Spotify"
func (v *View) colour(img image.Image) color.NRGBA // average, cached with the image in v.imgs
func shadow(gtx layout.Context, r image.Rectangle, radius int)
```

- [ ] **Step 1: Write the failing tests**

```go
func TestColoursStayReadable(t *testing.T) {
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	for _, c := range []color.NRGBA{white, {R: 255, G: 230, A: 255}, {R: 255, A: 255}, {B: 255, A: 255}, {A: 255}} {
		glass, scrim := tint(c), tint(c)
		glass.A, scrim.A = bgA, scrimA
		bg := over(white, glass) // worst case: white window behind the card
		if got := contrast(over(bg, dimColor), bg); got < 4.5 {
			t.Errorf("%v: dim text on card %.1f", c, got)
		}
		cover := over(white, scrim) // worst case: white cover under the fade
		if got := contrast(over(cover, dimColor), cover); got < 4.5 {
			t.Errorf("%v: artist on cover %.1f", c, got)
		}
		if got := contrast(accent(c), bg); got < 3 {
			t.Errorf("%v: wave %.1f", c, got)
		}
	}
}

func TestAverage(t *testing.T) {
	red := color.NRGBA{R: 200, A: 255}
	img := image.NewNRGBA(image.Rect(5, 5, 45, 45))
	draw.Draw(img, img.Bounds(), image.NewUniform(red), image.Point{}, draw.Src)
	if got := average(img); got != red {
		t.Errorf("solid: %v", got)
	}
	for _, img := range []image.Image{nil, image.NewNRGBA(image.Rectangle{})} {
		if got := average(img); got != nearBlack {
			t.Errorf("no pixels: %v", got)
		}
	}
}

func TestPlayerName(t *testing.T) {
	for in, want := range map[string]string{
		"org.mpris.MediaPlayer2.spotify":               "Spotify",
		"org.mpris.MediaPlayer2.firefox.instance_1_23": "Firefox",
		"org.mpris.MediaPlayer2.":                      "",
		"":                                             "",
	} {
		if got := playerName(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
```

- [ ] **Step 2: Run `go test -tags nowayland ./internal/ui`.** Expected: build failure, `tint` undefined.

- [ ] **Step 3: Implement the helpers.** `tint` scales the colour down until its relative luminance is at most 0.02; a colour darker than `nearBlack` becomes `nearBlack`. `accent` mixes towards white until luminance is at least 0.4. `imgs` stores the `ImageOp` and the average together.

- [ ] **Step 4: Draw the card** (positions from the card's top-left, dp)

| Part | Where | How |
| --- | --- | --- |
| Shadow | behind card and peeks | 8 rounded rects, growing 2 each, moved down 4, black at alpha 6 each |
| Background | whole card, radius 30 | vertical gradient `tint` → `nearBlack`, both at `bgA` |
| Cover | x 12, y 12, 316×176, radius 22 | `widget.Cover`; no cover: `fgColor` at alpha 0x18 |
| Cover fade | on the cover | clear at its y 64 → `tint` at `scrimA` from y 112 down |
| Title, artist | inset 16, bottom 14 of the cover | 20 bold `fgColor`; 14 `dimColor`; one line each |
| Player | y 200 | 20 dot in `accent` with the initial in `nearBlack`, then name at 13 dim; nothing if the name is empty |
| Bar | y 228, 16 high hit area, inset 16 | played: wave in `accent`, 3 thick, amplitude 3, length 22, one wavelength per 1.5 s; rest: 3 thick line, `fgColor` alpha 0x40; knob radius 6 `fgColor` |
| Times | y 246 | elapsed left, length right, 12 dim |
| Buttons | y 276, centred, 50 round, 16 apart | `fgColor` alpha 0x20, 0x38 hovered; icon 28; scaled to 0.92 while pressed |

The wave's amplitude eases between 0 and 3 over about 200 ms when playback pauses or resumes. Request the next frame while the card is shown and playing, or while the amplitude is still easing; this replaces the once-a-second redraw for tracks with a length. Seeking keeps `seekAt`. Track length 0: skip bar and times, keep everything else in place. Keep the button descriptions.

`main.go`: `th.Face = "Noto Sans, Go"`.

- [ ] **Step 5: Run the Task 1 Step 6 command.** Expected: no warnings, all pass.

- [ ] **Step 6: Visual check.** Render and look at: playing with a colourful cover, paused, white cover, no cover, length 0, no player, long title, Arabic title. Compare with the spec's sketch and fix what is off.

- [ ] **Step 7: Commit** `feat(ui): Pebbly-style now-playing card`

---

### Task 3: Peeks

**Files:**
- Modify: `internal/ui/view.go`
- Test: `internal/ui/view_test.go`

**Interfaces:**
- Consumes: `nearBlack`, `accent`, `over`, `View.colour`, `shadow` from Task 2.
- Produces: `func titleMax(w int, detail string) int`, the widest a peek title may be in a row `w` wide.

- [ ] **Step 1: Write the failing test**

```go
func TestTitleLeavesRoomForDetail(t *testing.T) {
	if got := titleMax(300, "Artist"); got != 195 { // 65 %
		t.Errorf("with detail: %d", got)
	}
	if got := titleMax(300, ""); got != 300 {
		t.Errorf("alone: %d", got)
	}
}
```

- [ ] **Step 2: Run `go test -tags nowayland ./internal/ui`.** Expected: build failure, `titleMax` undefined.

- [ ] **Step 3: Draw the peek**

- Pill 320×40, fully round, `nearBlack` at `bgA`, with a horizontal gradient from the event colour at alpha 0x60 (left edge) to clear at 45 % of the width.
- 28 circle, inset 6: the image cropped to fill, or the icon (18, `fgColor`) on the event colour.
- Text 14, inset 10 from the circle: bold title, ` · `, dim detail. The separator appears only when both are non-empty.
- Event colour and icon: text `#7C6BF0` `ContentContentCopy`; image `#3B8BFF` `ImageImage`; screenshot `#35C759` `ImagePhotoCamera`; track `accent(v.colour(art))`, cover or the neutral placeholder.
- Track only: three bars (3 wide, 2 apart, 5–14 high, out of phase) between circle and text. They move while `ms.Status` is playing, requesting frames only then, and rest at 5 otherwise.
- Open: same condition as today, event colour at alpha 0x60, `fgColor` text 12, fully round, inset 12×5, right margin 6.
- "Nothing playing" uses the same pill with no circle and no glow, text centred.

- [ ] **Step 4: Run the Task 1 Step 6 command.** Expected: no warnings, all pass.

- [ ] **Step 5: Visual check.** Render each kind, plus: text with Open, screenshot with no thumbnail, long title with artist, track before its cover has loaded.

- [ ] **Step 6: Commit** `feat(ui): Pebbly-style peeks`

---

### Task 4: On-screen approval

The installed service is already running, and two pills would overlap. **Ask the owner before stopping it.**

- [ ] **Step 1:** Build to the scratchpad, `systemctl --user stop gopill`, run the new binary from outside VS Code's terminal (see README).
- [ ] **Step 2: Try it for real:** hover from the top edge across the gap; leave and re-enter mid-close; seek, previous, pause, next; copy text, a URL and an image; take a screenshot; click Open; click something just beside the card in its shadow; open the card over a white page and a dark one to judge the transparency.
- [ ] **Step 3:** CPU while hidden: `top -b -d 5 -n 2 -p <pid>`. Expected: about 0 %.
- [ ] **Step 4:** Owner looks and approves, or lists changes. After approval and only if the owner wants it: install the binary and restart the service; otherwise restart the old one.
