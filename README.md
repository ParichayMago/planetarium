Planetarium: the night sky from a chosen place and time, for planning an evening's observing.

## Running

    go run .

Shows the sky from Hexham (54.97°N, 2.10°W). It opens on the current time and follows the clock every 30 seconds. Type a date (YYYY-MM-DD) and a 24-hour time (HH:MM) in UK local time and press Show or Enter to see any other moment; Now goes back to following the clock. Needs a C compiler and the OpenGL/X11 development headers that Fyne requires. Tests: `go test ./...`; set `SKY_PNG=/tmp/sky.png` to also write a snapshot of the view.

Running time: in the row of time controls under the sky, type a speed (times real time, e.g. `600`, or pick one from the Speeds list, from real time up to 1 day a second; the most is 1,000,000) and press the play button to run the sky forwards or the rewind button to run it backwards. The square stop button holds it where it is. Changing the speed while it runs takes effect straight away. The −1d, −1h, −1m, +1m, +1h and +1d buttons nudge the moment, and keep running if it was running. A day step keeps the same clock time in the place's zone, so it is 23 or 25 hours long when the clocks change. Typing in the date or time fields, Show or Now stops the run; Now goes back to following the clock.

The Sun is drawn where it really is (to about 0.01°, no refraction), labelled and with a glow, whenever it is above the horizon. The sky follows its altitude: pale blue by day, darkening through civil, nautical and astronomical twilight to the full night sky once the Sun is 18° below the horizon, with the stars fading in as it darkens (only the brightest show in civil twilight and none by day). The caption under the date says how high or low the Sun is and which stage of twilight that makes it, so running the clock into the evening shows you when it is properly dark. By day the grid and captions switch to white and a dark backing so they stay readable.

The view is what you'd see standing in the garden: it starts facing south with the horizon along the bottom. Drag with the mouse to turn round or look higher, and scroll to zoom. The corner shows which way you're facing.

An altitude and azimuth grid is drawn over the sky with the degrees written on the lines, so you can tell how high you're looking and which way even when the horizon is out of view. The spacing follows the zoom. The "Altitude and azimuth grid" tick box under the sky switches it off.

Places: the place controls are hidden to leave room for the sky; press Place… at the bottom left to show them and Hide place to put them away again. It opens on Hexham. Type a name, a latitude and a longitude (decimal degrees, signed or with a hemisphere letter: `55.23 N`, `2.59 W`, `-33.87`) and press Go to place or Enter in any of those fields. Hexham and Kielder are in the drop-down, and every place you add is saved, with its time zone, in `planetarium/places.json` inside your settings folder (`~/.config` on Linux, or `$XDG_CONFIG_HOME`) and is back next time. If that file is damaged it is kept as `places.json.bad` and the built-in places are used. Times are written in the time zone field (an IANA name such as `Europe/London` or `Australia/Sydney`, which defaults to Europe/London); changing place keeps the same moment and only rewrites it in the new zone.
