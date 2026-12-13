# gopill: copy text from a screenshot

Date: 2026-12-13 · Status: approved 2026-12-13

## Intent

Get text out of things that can't be selected (videos, error dialogs, slides) straight from the
pop-up that already appears after a screenshot.

First of three features the owner chose. Next: battery and Bluetooth pop-ups, then something to
show in the card when no music plays. A "command finished" pop-up was considered and dropped.

## Goals

- A **Copy text** button on the screenshot and copied-image pop-ups.
- Clicking it puts the image's text on the clipboard; the existing "Copied" pop-up confirms it.

## Non-goals

- Reading images automatically, without a click.
- Choosing a language or region in gopill, or correcting OCR mistakes.
- New dependencies in `go.mod`.

## Anti-goals

- Overwriting something the user copied while the image was being read.
- Freezing the UI loop while reading.

## Constraints

- `tesseract` 5 is installed on the target machine with English only.
- Gio's X11 backend can already write the clipboard (`clipboard.WriteCmd`). It also sets the
  primary selection, so middle-click pastes the same text.
- gopill's own clipboard watcher sees that write as a normal copy, so "Copied" needs no new code.
- Measured on generated terminal screenshots: about 0.2 s for an 800×160 crop and 0.9 s for a
  1920×1080 screen with little text. A 1920×1080 screen full of small text takes 5–9 s. Small slips such as `main. load` for `main.load`; one long line was broken up on the
  full screen. Doubling the image size did not fix the slips, so images are read as they are.

## Approaches

| | Approach | Trade-off | Verdict |
| --- | --- | --- | --- |
| A | Run the `tesseract` program on click | Needs it installed; nothing added to the build | **Chosen** |
| B | Build the OCR library in through cgo | No separate program; a new dependency for little gain | Rejected |
| C | Read every screenshot automatically | No click; wastes CPU and replaces the image just copied | Rejected |

## Design

```
 (thumb)  Screenshot        [Copy text] [Open]
 (icon)   Reading text…
 (icon)   Copied · panic: runtime error: index…
```

- The screenshot pop-up drops the filename to make room for the second button.
- On click the pop-up changes to "Reading text…" and `tesseract` runs in its own goroutine with a
  10 s limit. A screenshot is read from its file, a copied image from the bytes already in memory.
- Text found: trimmed and written to the clipboard.
- No text: "No text found". Failure or timeout: "Couldn't read text", with the reason in the log.
- "Reading text…" stays until the read ends, however long that takes.
- A copy made while reading wins: the result is thrown away and "Reading text…" goes away.
- `tesseract` missing: the button is not shown. Open works as before.
- All installed language packs are used, except `osd`, which only detects orientation.

## Left to the builder

Function names, where the new code lives, button spacing, and icon for the new messages.
