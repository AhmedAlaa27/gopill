# gopill: battery and Bluetooth pop-ups

Date: 2026-12-13 · Status: approved 2026-12-13

## Intent

Show at a glance that the charger went in or out, that the battery is running low, and that a
Bluetooth device connected. The owner has GNOME's notification banners turned off, so these are
easy to miss. Second of the three features the owner chose.

## Goals

```
 (bolt)     Charging · 64%
 (battery)  On battery · 64%
 (battery)  Battery low · 20%
 (red)      Battery critical · 5%      stays until hovered
 (headset)  WH-1000XM4 · 80%
 (headset)  WH-1000XM4 · Disconnected
```

- Critical stays until it is hovered, the charger goes in, or the battery is no longer critical
  (charged while suspended). If another pop-up or the card covers it, it comes back afterwards.
  All others follow the normal 3 s rule.
- Low and critical come from UPower's own warning level (20 % and 5 % on the target machine).
- Bluetooth pop-ups for every device except phones, which reconnect by themselves.
- The level is shown only if the device reports one; otherwise "Connected".
- Pop-ups show even when GNOME's banners are off, like the copy pop-ups.

## Non-goals

- A pop-up for the state at startup; only changes count.
- Settings for thresholds, devices or colours.
- A "fully charged" pop-up, or warnings about a low headset battery.

## Anti-goals

- Polling, or redrawing while a critical pop-up waits on screen.
- Announcing the same warning again at every percent.
- Starting UPower or BlueZ: if the user stopped one, it stays stopped.

## Approaches

| | Approach | Trade-off | Verdict |
| --- | --- | --- | --- |
| A | Signals from UPower and BlueZ on the system bus | No polling, no new dependency | **Chosen** |
| B | Read `/sys/class/power_supply` | No D-Bus; needs polling and has no Bluetooth | Rejected |
| C | Catch GNOME's own notifications | Least code; tied to GNOME's wording and language | Rejected |

## Calls made while writing this down

- At 100 % the pop-up says "Plugged in · 100%": "Charging" would be wrong.
- A waiting critical pop-up keeps the percentage it appeared with.
- A headset often reports its level a moment after connecting. "Connected" shows at once and is
  replaced by the level when it arrives.

## Left to the builder

Names, icons and colours, and where the code lives.
