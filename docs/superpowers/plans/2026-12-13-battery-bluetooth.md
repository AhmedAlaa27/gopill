# Battery and Bluetooth Pop-ups Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Peeks for charger in/out, low and critical battery, and Bluetooth devices connecting or disconnecting.

**Architecture:** A new `internal/hw` package holds one system-bus connection, listens to UPower and BlueZ signals, and sends one `Event` per change. `main` turns each into a `ui.Peek`. The model gains a "hold" peek, used for critical battery: it has no timeout and returns after anything that covers it.

**Tech Stack:** Go 1.27, `github.com/godbus/dbus/v5` (already used for MPRIS), patched Gio.

**Spec:** `docs/superpowers/specs/2026-12-13-battery-bluetooth-design.md`

## Global Constraints

- No new dependencies; no edits to `third_party/gio` or to existing tests.
- Build and test with `-tags nowayland`, on packages `. ./internal/...`.
- Exact copy: `Charging`, `Plugged in`, `On battery`, `Battery low`, `Battery critical`, `Connected`, `Disconnected`; percentages as `64%`.
- No polling. A waiting critical peek leaves `Model.Expiry()` zero and `Tick` false, so nothing redraws.
- Work on branch `feat/battery-bluetooth`.

## Review Focus

1. **Critical arrives while the card is open, or a copy covers it** → it shows once the card closes or the copy hides. (Task 1: `TestHoldReturns`.)
2. **Charger goes in while critical is covered** → it never comes back. (Task 1: `TestReleaseWhileCovered`.)
3. **The level keeps dropping after a warning** → each warning shows once. (Task 2: `TestPowerEvents`.)
4. **A device reports its level late, never, or is removed while disconnecting** → level when known, else "Connected"; no crash, no empty name. (Task 2: `TestBluetoothEvents`.)
5. **No battery, or UPower or BlueZ not running or started later** → no false pop-up, and the other service still works. (Task 2: `TestPowerEvents` without a battery, `TestServiceStartsLate`.)

## File Structure

| File | Change |
|---|---|
| `internal/ui/model.go` | Modify: hold peeks, `Release`, five peek kinds |
| `internal/ui/hold_peek_test.go` | Create |
| `internal/hw/hw.go`, `internal/hw/hw_test.go` | Create: system-bus watcher |
| `internal/ui/view.go` | Modify: icon and colour per new kind |
| `main.go`, `main_test.go` | Modify: goroutine, event to peek (add tests, change none) |
| `README.md` | Modify: one feature bullet |

---

### Task 1: Peeks that wait

**Files:**
- Modify: `internal/ui/model.go`
- Test: `internal/ui/hold_peek_test.go`

**Interfaces:**
- Produces: `ui.Peek.Hold bool`; `func (m *Model) Release(now time.Time)`, which drops the waiting peek and hides it if it is on screen.

- [ ] **Step 1: Write the failing tests**

Each starts from `m.ShowPeek(Peek{Title: "critical", Hold: true}, at(0))` unless stated. "Shows X" means `Phase() == Peeking` and `Peek().Title == X`.

| Test | Asserts |
|---|---|
| `TestHoldStays` | after `Tick(at(time.Hour))` it still shows `critical`, `Expiry()` is zero, `Tick` returned false |
| `TestHoldReturns` | (a) a normal peek at 1 s covers it; after its 3 s, shows `critical`. (b) `Dismiss` of the normal peek: same. (c) `Hold` peek arriving while the card is open: not shown until `Hover(false)`, then shows `critical` |
| `TestHoverEndsHold` | `Hover(true)`, `Hover(false)` at 2 s → hidden after 3 more seconds, and a later normal peek hides to `Hidden` |
| `TestHoverEndsHoldUnderPointer` | a normal peek is hovered, then the hold peek arrives; `Hover(false)` starts the normal 3 s |
| `TestRelease` | on screen: `Phase()` becomes `Hidden` |
| `TestReleaseWhileCovered` | covered by a normal peek: that peek stays, then hides to `Hidden` |

- [ ] **Step 2: Run them to make sure they fail**

Run: `go test -tags nowayland -run 'Hold|Release' ./internal/ui/`
Expected: build failure naming `Hold` and `Release`.

- [ ] **Step 3: Implement in `model.go`**

- New field `held *Peek`. `ShowPeek` stores a `Hold` peek there before its card check, and gives it no expiry.
- One helper `rest(now)`: shows `held` if set, otherwise goes to `Hidden`. `Tick`'s expiry, `Dismiss` and the card branch of `Hover(false)` call it instead of `setPhase(Hidden)`.
- Any `Hover` while a hold peek is on screen clears `held` and `peek.Hold`, so the normal rules take over.

- [ ] **Step 4: Run the package's tests**

Run: `go test -tags nowayland ./internal/ui/`
Expected: PASS, existing tests included.

- [ ] **Step 5: Commit**

```bash
git add internal/ui && git commit -m "feat(ui): peeks that wait until seen"
```

### Task 2: Watch UPower and BlueZ

**Files:**
- Create: `internal/hw/hw.go`
- Test: `internal/hw/hw_test.go`

**Interfaces:**
- Produces: `func Watch(ctx context.Context, out chan<- Event) error` (returns when ctx ends or the bus goes away, like `media.Watch`), and

```go
type Kind int

const (
	PluggedIn Kind = iota
	Unplugged
	Low
	Critical
	Connected
	Disconnected
)

// Event is one change. Percent is -1 when unknown; Name and Audio are set for Bluetooth only.
type Event struct {
	Kind    Kind
	Percent int
	Name    string
	Audio   bool
}
```

- [ ] **Step 1: Write the failing tests**

A private `dbus-daemon` as in `internal/media/watch_test.go`, with its address in `DBUS_SYSTEM_BUS_ADDRESS`. The test owns `org.freedesktop.UPower` and `org.bluez` on it through `prop.Export`, so the real services are never touched. "Nothing" means no event within 300 ms.

`TestPowerEvents`, in order, starting on AC at 64 %, warning level 1:

| Change | Expect |
|---|---|
| start | nothing |
| `OnBattery` true | `{Unplugged, 64}` |
| `Percentage` 19.6, then `WarningLevel` 3 | `{Low, 20}` |
| `Percentage` 18 | nothing |
| `Percentage` 5, then `WarningLevel` 4 | `{Critical, 5}` |
| `WarningLevel` 5 | nothing |
| `OnBattery` false, then `WarningLevel` 1 | `{PluggedIn, 5}` |

Sub-test with `IsPresent` false: `OnBattery` true → nothing.

`TestBluetoothEvents`:

| Change | Expect |
|---|---|
| headset (`Icon` `audio-headset`, `Alias` `WH`) connects | `{Connected, -1, "WH", true}` |
| `InterfacesAdded` with `org.bluez.Battery1` `Percentage` 80 | `{Connected, 80, "WH", true}` |
| it disconnects | `{Disconnected, -1, "WH", true}` |
| mouse with `Battery1` already there connects | `{Connected, 55, "Mouse", false}` |
| phone (`Icon` `phone`) connects, disconnects | nothing |
| `Connected` false from a path with no readable properties | nothing |

`TestServiceStartsLate`: `Watch` starts with neither name owned; UPower then appears on battery at warning level 3 → nothing; `OnBattery` false → `{PluggedIn, …}`.

- [ ] **Step 2: Run them to make sure they fail**

Run: `go test -tags nowayland ./internal/hw/`
Expected: build failure, `undefined: Watch`.

- [ ] **Step 3: Implement `hw.go`**

- Matches, each with its sender: `PropertiesChanged` on `/org/freedesktop/UPower` and on `.../devices/DisplayDevice`; `PropertiesChanged` with arg0 `org.bluez.Device1`; `InterfacesAdded` from `org.bluez`; `NameOwnerChanged` for `org.freedesktop.UPower`.
- **Power:** on any UPower signal, re-read `OnBattery`, `IsPresent`, `Percentage` (rounded) and `WarningLevel`, and compare with the last reading. The first successful reading is only a baseline. Levels 4 and 5 both count as critical; only a rise sends an event. The charger event comes before a warning from the same reading. A failed read is skipped.
- **Bluetooth:** on a `Connected` change, read the device's `Device1` and `Battery1`. No readable `Device1`, or `Icon` `phone`: no event. `Audio` is `Icon` starting with `audio-`.
- A missing service at startup is not an error.

- [ ] **Step 4: Run the tests**

Run: `go test -tags nowayland -race -count=3 ./internal/hw/`
Expected: PASS, none skipped.

- [ ] **Step 5: Commit**

```bash
git add internal/hw && git commit -m "feat(hw): watch battery and Bluetooth changes"
```

### Task 3: Show them

**Files:**
- Modify: `internal/ui/model.go` (kinds), `internal/ui/view.go` (`peek`), `main.go`, `main_test.go`, `README.md`

**Interfaces:**
- Consumes: `hw.Watch`, `hw.Event`, `ui.Peek.Hold`, `Model.Release`.
- Produces: `ui.PeekCharger`, `PeekBattery`, `PeekCritical`, `PeekBluetooth`, `PeekHeadset`; in `main`, `func hwPeek(ev hw.Event) ui.Peek`.

- [ ] **Step 1: Write the failing test**

`TestHwPeek` in `main_test.go`, comparing whole `ui.Peek` values:

| Event | Peek (Kind, Title, Detail) |
|---|---|
| `{PluggedIn, 64}` | `PeekCharger`, `Charging`, `64%` |
| `{PluggedIn, 100}` | `PeekCharger`, `Plugged in`, `100%` |
| `{Unplugged, 64}` | `PeekBattery`, `On battery`, `64%` |
| `{Low, 20}` | `PeekBattery`, `Battery low`, `20%` |
| `{Critical, 5}` | `PeekCritical`, `Battery critical`, `5%`, `Hold: true` |
| `{Connected, 80, "WH", true}` | `PeekHeadset`, `WH`, `80%` |
| `{Connected, -1, "Mouse", false}` | `PeekBluetooth`, `Mouse`, `Connected` |
| `{Disconnected, -1, "WH", true}` | `PeekHeadset`, `WH`, `Disconnected` |

- [ ] **Step 2: Run it to make sure it fails**

Run: `go test -tags nowayland -run TestHwPeek .`
Expected: build failure, `undefined: hwPeek`.

- [ ] **Step 3: Implement**

- `hwPeek` as above; device names go through `ui.PreviewText(name, 60)`.
- A goroutine like the MPRIS one: `hw.Watch` with the fixed 5 s retry. On an event: `PluggedIn` calls `m.Release` first, then every event calls `m.ShowPeek(hwPeek(ev), e.Now)`.
- Icons and colours in `view.peek`:

| Kind | Icon | Colour |
|---|---|---|
| `PeekCharger` | `icons.ImageFlashOn` | `#35c759` |
| `PeekBattery` | `icons.DeviceBatteryStd` | `#f5a524` |
| `PeekCritical` | `icons.DeviceBatteryAlert` | `#ff453a` |
| `PeekBluetooth` | `icons.DeviceBluetooth` | `#3b8bff` |
| `PeekHeadset` | `icons.HardwareHeadset` | `#3b8bff` |

- `README.md`: a **Battery and Bluetooth** bullet after **Pop-ups**, saying what shows, that critical waits until hovered or plugged in, and that phones are left out.

- [ ] **Step 4: Run every check**

```bash
gofmt -l main.go main_test.go internal
go vet -tags nowayland . ./internal/... && staticcheck -tags nowayland . ./internal/...
go build -tags nowayland -o gopill .
go test -tags nowayland -race . ./internal/...
```

Expected: no output from the first two lines, the build succeeds, all tests PASS.

- [ ] **Step 5: Drive the real app on a private display**

On a private Xvfb with its own `HOME` and a private system bus carrying fake UPower and BlueZ services, send each event and take a screenshot of each peek. Check that text fits, that critical stays past 5 s and returns after a copy, and that plugging in removes it.

- [ ] **Step 6: Commit**

```bash
git add main.go main_test.go internal/ui README.md docs/superpowers
git commit -m "feat: battery and Bluetooth pop-ups"
```

- [ ] **Step 7: Live check with the owner, before merging**

With the owner's go-ahead: unplug and replug the charger; connect and disconnect the headset, and note whether a level appears.
