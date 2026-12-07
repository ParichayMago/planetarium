Planetarium: the night sky from a chosen place and time, for planning an evening's observing.

## Running

    go run .

Shows the sky from Hexham (54.97°N, 2.10°W). It opens on the current time and follows the clock every 30 seconds. Type a date (YYYY-MM-DD) and a 24-hour time (HH:MM) in UK local time and press Show or Enter to see any other moment; Now goes back to following the clock. Needs a C compiler and the OpenGL/X11 development headers that Fyne requires. Tests: `go test ./...`; set `SKY_PNG=/tmp/sky.png` to also write a snapshot of the view.

The view is what you'd see standing in the garden: it starts facing south with the horizon along the bottom. Drag with the mouse to turn round or look higher, and scroll to zoom. The corner shows which way you're facing.

An altitude and azimuth grid is drawn over the sky with the degrees written on the lines, so you can tell how high you're looking and which way even when the horizon is out of view. The spacing follows the zoom. The "Altitude and azimuth grid" tick box under the sky switches it off.
