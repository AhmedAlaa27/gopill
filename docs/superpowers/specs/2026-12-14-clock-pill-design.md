# gopill: clock when nothing plays

Date: 2026-12-14 · Status: approved 2026-12-14

Last of the three features the owner chose. Hovering with no player used to show "Nothing playing",
which says nothing useful. Show the time and date instead: `2:32 PM · Monday, 14 December`.

- Same small pill; only its text changes. Always the 12-hour format, matching the owner's GNOME clock.
- The text follows the clock while the pill is open. Nothing runs while it is hidden.
- When a player appears, the normal card takes over as before.

**Non-goals:** meetings, battery, weather, a 24-hour setting.

**Approaches:** A, new text in the same pill (**chosen**: smallest change). B, a bigger clock card:
easier to read from afar, but needs a new size and covers more of the window below.
