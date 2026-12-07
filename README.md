Planetarium: the night sky from a chosen place and time, for planning an evening's observing.

## Running

    go run .

Shows the sky now from Hexham (54.97°N, 2.10°W), redrawn every 30 seconds. Needs a C compiler and the OpenGL/X11 development headers that Fyne requires. Tests: `go test ./...`; set `SKY_PNG=/tmp/sky.png` to also write a snapshot of the view.
