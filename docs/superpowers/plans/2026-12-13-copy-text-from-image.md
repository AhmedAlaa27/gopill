# Copy Text From an Image Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A "Copy text" button on the screenshot and copied-image peeks that puts the image's text on the clipboard.

**Architecture:** A new `internal/ocr` package runs the `tesseract` program with the image on stdin. `main` starts it in a goroutine on click, and the result comes back through the existing `events` channel. The UI loop writes the text with Gio's `clipboard.WriteCmd`; the existing clipboard watcher then shows "Copied" by itself.

**Tech Stack:** Go 1.27, `os/exec`, patched Gio in `third_party/gio`, `github.com/jezek/xgb`, `tesseract` 5 (runtime only).

**Spec:** `docs/superpowers/specs/2026-12-13-copy-text-from-image-design.md`

## Global Constraints

- No new dependencies in `go.mod`; no edits to `third_party/gio`; no edits to existing tests.
- Build and test with `-tags nowayland`, on packages `. ./internal/...`.
- Exact copy: button `Copy text`; messages `Reading text…`, `No text found`, `Couldn't read text`.
- Time limit for one read: 10 s. The UI loop never waits for `tesseract`.
- Work on branch `feat/copy-text`, not on `main`.

## Review Focus

1. **Something else is copied while reading, a password included** → the newer copy stays. Passwords never reach `main` as an event, so `main` compares a counter instead. (Task 2: `TestCopiesCountsSecrets`; Task 3: `TestReadResult`.)
2. **Image with no text** → "No text found", clipboard untouched. (Task 1: `TestTextBlank`; Task 3: `TestReadResult`.)
3. **Screenshot deleted before the click, or a broken image** → "Couldn't read text", no crash. (Task 1: `TestTextBadImage`; Task 3: `TestReadImageMissingFile`.)
4. **`tesseract` hangs** → stopped at the time limit and reported as a failure. (Task 1: `TestTextTimeout`.)
5. **`tesseract` or its languages missing** → no button without the program; an error, not a crash, without languages. (Task 1: `TestAvailable`, `TestLangs`.)

## File Structure

| File | Change |
|---|---|
| `internal/ocr/ocr.go`, `internal/ocr/ocr_test.go` | Create: run `tesseract`, return trimmed text |
| `internal/clip/clip.go` | Modify: count every clipboard change |
| `internal/clip/copies_test.go` | Create: test for the counter |
| `internal/ui/model.go`, `internal/ui/view.go` | Modify: which peeks hold an image; second button |
| `internal/ui/image_peek_test.go` | Create: test for `HasImage` |
| `main.go`, `main_test.go` | Modify / create: wiring, and the decision on a finished read |
| `README.md` | Modify: feature and optional `tesseract-ocr` package |

---

### Task 1: Read text with tesseract

**Files:**
- Create: `internal/ocr/ocr.go`
- Test: `internal/ocr/ocr_test.go`

**Interfaces:**
- Produces: `ocr.Available() bool`; `ocr.Text(ctx context.Context, img []byte) (string, error)`, where `"", nil` means the image has no text.

- [ ] **Step 1: Write the failing tests**

Helpers: `needTesseract(t)` skips when the program is missing. `fake(t, script string)` writes an executable `#!/bin/sh` script named `tesseract` to a temp dir and sets `PATH` to that dir only. `picture(t, s string) []byte` returns a 600×80 white PNG with `s` drawn in black 32 px Go Regular (`golang.org/x/image/font/opentype` and `.../gofont/goregular`).

| Test | Asserts |
|---|---|
| `TestText` | `Text(ctx, picture(t, "Hello gopill 42"))` is exactly `"Hello gopill 42"`, nil error |
| `TestTextBlank` | `Text(ctx, picture(t, ""))` is `"", nil` |
| `TestTextBadImage` | `Text(ctx, []byte("not an image"))` and `Text(ctx, nil)` both return an error |
| `TestTextTimeout` | with `fake(t, "exec /bin/sleep 5")` and a 100 ms context, returns an error in under 2 s |
| `TestAvailable` | false with `PATH` set to an empty dir, true with `fake(t, "exit 0")` |

```go
func TestLangs(t *testing.T) {
	const head = "List of available languages in \"/usr/share/tessdata/\" (3):\n"
	for in, want := range map[string]string{
		head + "ara\neng\nosd\n": "ara+eng",
		head + "eng\nosd\n":      "eng",
		head + "osd\n":           "",
		"":                       "",
	} {
		if got := langs(in); got != want {
			t.Errorf("langs(%q) = %q, want %q", in, got, want)
		}
	}
}
```

- [ ] **Step 2: Run them to make sure they fail**

Run: `go test -tags nowayland ./internal/ocr/`
Expected: build failure, `undefined: Text`, `Available` and `langs`.

- [ ] **Step 3: Implement `ocr.go`**

- `Available() bool`: `exec.LookPath("tesseract")` succeeds.
- `langs(list string) string`: drops the first (heading) line, blank lines and `osd`, and joins the rest with `+`.
- `Text`: gets languages from the stdout of `tesseract --list-langs` on each call, so a new language pack needs no restart; returns an error if there are none. Then runs `tesseract stdin stdout -l <langs>` with `img` on stdin. Both calls use `exec.CommandContext(ctx, …)`. Returns stdout through `strings.TrimSpace`; errors include `tesseract`'s stderr.

- [ ] **Step 4: Run the tests**

Run: `go test -tags nowayland -v ./internal/ocr/`
Expected: all PASS, none skipped on the target machine.

- [ ] **Step 5: Commit**

```bash
git add internal/ocr
git commit -m "feat(ocr): read text from an image with tesseract"
```

### Task 2: Count clipboard changes

**Files:**
- Modify: `internal/clip/clip.go` (the event goroutine in `Watch`)
- Test: `internal/clip/copies_test.go`

**Interfaces:**
- Produces: `clip.Copies() uint64`, the number of CLIPBOARD owner changes `Watch` has seen. Safe to call from any goroutine.

- [ ] **Step 1: Write the failing test**

```go
func TestCopiesCountsSecrets(t *testing.T) {
	startX(t)
	out := watchX(t)
	o := newOwner(t)
	before := Copies()
	o.take()
	o.replyTargets(o.next("TARGETS"), "TARGETS", "UTF8_STRING", secretHint)
	if got := Copies() - before; got != 1 {
		t.Fatalf("counted %d changes, want 1", got)
	}
	select {
	case it := <-out:
		t.Fatalf("secret copy was reported: %q", it.Text)
	case <-time.After(300 * time.Millisecond):
	}
}
```

- [ ] **Step 2: Run it to make sure it fails**

Run: `go test -tags nowayland -run TestCopies ./internal/clip/`
Expected: build failure, `undefined: Copies`.

- [ ] **Step 3: Implement `Copies() uint64`**

A package-level `atomic.Uint64`, incremented in the goroutine that calls `x.WaitForEvent`, for each `xfixes.SelectionNotifyEvent` and before it is queued. Counting there, not after the read, means a copy counts even while `Watch` is still busy with the previous one. Secrets are counted but still never read.

- [ ] **Step 4: Run the package's tests**

Run: `go test -tags nowayland -race ./internal/clip/`
Expected: PASS, the existing tests included.

- [ ] **Step 5: Commit**

```bash
git add internal/clip
git commit -m "feat(clip): count clipboard changes"
```

### Task 3: The button and its wiring

**Files:**
- Modify: `internal/ui/model.go`, `internal/ui/view.go` (`Action`, `View`, `Layout`, `peek`), `main.go`, `README.md`
- Test: `internal/ui/image_peek_test.go`, `main_test.go`

**Interfaces:**
- Consumes: `ocr.Available() bool`, `ocr.Text(ctx, img) (string, error)`, `clip.Copies() uint64`.
- Produces: `ui.ActCopyText`; `ui.View.CopyText bool` (show the button); `func (p ui.Peek) HasImage() bool`. In `main`: `type readDone struct { copies uint64; text string; err error }`, `func (r readDone) result(copies uint64) (text, msg string)`, `func readImage(p ui.Peek, png []byte) (string, error)`.

- [ ] **Step 1: Write the failing tests**

`TestHasImage` in `internal/ui`: true for `PeekImage` and `PeekScreenshot`, false for `PeekText` and `PeekTrack`.

In `main_test.go`:

```go
func TestReadResult(t *testing.T) {
	for _, c := range []struct {
		name      string
		r         readDone
		now       uint64
		text, msg string
	}{
		{"text", readDone{3, "hi", nil}, 3, "hi", ""},
		{"blank", readDone{3, "", nil}, 3, "", "No text found"},
		{"failed", readDone{3, "", errors.New("x")}, 3, "", "Couldn't read text"},
		{"newer copy wins", readDone{3, "hi", nil}, 4, "", ""},
		{"newer copy hides failure", readDone{3, "", errors.New("x")}, 4, "", ""},
	} {
		if text, msg := c.r.result(c.now); text != c.text || msg != c.msg {
			t.Errorf("%s: got %q, %q", c.name, text, msg)
		}
	}
}

func TestReadImageMissingFile(t *testing.T) {
	p := ui.Peek{Kind: ui.PeekScreenshot, OpenTarget: filepath.Join(t.TempDir(), "gone.png")}
	if _, err := readImage(p, nil); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("got %v, want not-exist", err)
	}
}
```

- [ ] **Step 2: Run them to make sure they fail**

Run: `go test -tags nowayland . ./internal/ui/`
Expected: build failures naming `HasImage`, `readDone` and `readImage`.

- [ ] **Step 3: Implement the UI half**

- Add a `copyText widget.Clickable` to `View`; a click returns `ActCopyText`.
- In `peek`, when `v.CopyText && p.HasImage()`, draw `Copy text` left of `Open`, in the same style and with the same 8 dp gap. Both buttons share one local helper, so the style exists once.

- [ ] **Step 4: Implement the `main` half**

- Once, before the loop: `view.CopyText = ocr.Available()`.
- The screenshot peek no longer sets `Detail`.
- `readImage` uses the file at `p.OpenTarget` for a screenshot and `png` for a copied image, then calls `ocr.Text` with a 10 s timeout.
- On `ActCopyText`, if `m.Peek().HasImage()`: take the peek, `clipPNG` and `clip.Copies()` first, show `ui.Peek{Kind: ui.PeekText, Title: "Reading text…"}`, then run `readImage` in a goroutine that logs any error and sends a `readDone`.
- On `readDone`: call `result(clip.Copies())`. If `text` is set, execute `clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(text))}`. If `msg` is set, show it as a `PeekText` title. If both are empty, do nothing.

- [ ] **Step 5: Update `README.md`**

Add a **Copy text** bullet after **Open**: screenshots and copied images get a button that puts their text on the clipboard, read locally by `tesseract`, only on click. Under Build, add the optional `sudo apt install tesseract-ocr`, and say that the button is hidden without it, that gopill needs a restart after installing it, and that extra language packs (such as `tesseract-ocr-deu`) are picked up automatically.

- [ ] **Step 6: Run every check**

```bash
gofmt -l main.go main_test.go internal
go vet -tags nowayland . ./internal/...
go build -tags nowayland -o gopill .
go test -tags nowayland -race . ./internal/...
```

Expected: no output from `gofmt` and `vet`, the build succeeds, all tests PASS.

- [ ] **Step 7: Try it for real, with the owner**

This replaces the owner's clipboard and swaps out the running service, so ask first. Then `systemctl --user stop gopill`, run `./gopill` from a normal terminal, and check:

1. Screenshot of some text → both buttons fit and "Screenshot" is not cut off. Copy text → "Reading text…", then "Copied · …".
2. Paste into a native Wayland app (Text Editor) and an XWayland app: the text arrives in both.
3. Copy an image in the browser → Copy text works, and "Copied image" is not cut off.
4. Screenshot of plain wallpaper → "No text found", and the clipboard still holds the screenshot.
5. Click Copy text on a full-screen shot, then copy a word elsewhere at once → the word stays.

Stop the test run and `systemctl --user start gopill`. Install the new binary only if the owner says so.

- [ ] **Step 8: Commit**

```bash
git add main.go main_test.go internal/ui README.md docs/superpowers
git commit -m "feat: copy text from screenshots and copied images"
```
