Where the files in this folder came from.

- `bsc5.dat`, `bsc5.readme`: the Bright Star Catalogue, 5th revised edition (Hoffleit and Warren, 1991), 9110 entries down to about magnitude 6.5. Fixed-width text; `bsc5.readme` gives the byte positions of every field. Public catalogue distributed by the astronomical data centres.
- `constellations.json`, `constellations.lines.json`, `messier.json`, `starnames.json`: from the d3-celestial project by Olaf Frohn, BSD 3-Clause (see `LICENSE-d3-celestial.txt`). GeoJSON with positions in degrees, J2000, right ascension given as longitude from -180 to 180. `starnames.json` is keyed by Hipparcos number and carries the HD number, which `bsc5.dat` also has.
