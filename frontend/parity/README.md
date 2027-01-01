# Design parity

The toolkit is meant to look exactly like Flowline. This check holds it to
that: it renders the same component markup twice, once with Flowline's own
stylesheet (`parity/flowline/*.css`, copied verbatim from the Flowline repo)
and once with `src/app.css` and `src/logs.css`, then compares the computed
style of every part.

    npm run parity

`npm run build` runs it first, so a change that moves a button, a chip or a
table row away from Flowline fails the build instead of shipping.

The compared properties are font size, weight and letter spacing, colour,
background, border, radius, padding, height and gap. Font family is left out:
the two apps ship different font stacks and only the metrics matter.

Each part is named in `parity/page.js`; the pair of selectors that has to match
is listed there too. A value that is allowed to differ goes in `EXEMPT` in
`parity/index.js` with the reason, so nothing is skipped silently.

The check needs Chrome or Edge. Set `CHROME_BIN` if it is not in a usual place.
`PARITY_SKIP=1` bypasses it, and says so in the output.
