package pdf

// Widths of the three base fonts, in thousandths of an em, for the characters
// a log export actually carries. Helvetica's and Helvetica-Bold's come from the
// standard AFM tables; Courier is fixed pitch.
var helvetica = [95]float64{
	278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278, // space../
	556, 556, 556, 556, 556, 556, 556, 556, 556, 556, // 0-9
	278, 278, 584, 584, 584, 556, 1015, // :;<=>?@
	667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, 722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, // A-Z
	278, 278, 278, 469, 556, 333, // [\]^_`
	556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, 556, 556, 556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500, // a-z
	334, 260, 334, 584,
}

var helveticaBold = [95]float64{
	278, 333, 474, 556, 556, 889, 722, 238, 333, 333, 389, 584, 278, 333, 278, 278,
	556, 556, 556, 556, 556, 556, 556, 556, 556, 556,
	333, 333, 584, 584, 584, 611, 975,
	722, 722, 722, 722, 667, 611, 778, 722, 278, 556, 722, 611, 833, 722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611,
	333, 278, 333, 584, 556, 333,
	556, 611, 556, 611, 556, 333, 611, 611, 278, 278, 556, 278, 889, 611, 611, 611, 611, 389, 556, 333, 611, 556, 778, 556, 556, 500,
	389, 280, 389, 584,
}

// Width reports how wide a string is, in points, at the given size.
func Width(font string, size float64, text string) float64 {
	bytes := Sanitize(text)
	total := 0.0
	for _, c := range bytes {
		total += charWidth(font, c)
	}
	return total * size / 1000
}

func charWidth(font string, c byte) float64 {
	if font == "F3" {
		return 600
	}
	table := &helvetica
	if font == "F2" {
		table = &helveticaBold
	}
	switch {
	case c >= 32 && c <= 126:
		return table[c-32]
	case c == 0xB7 || c == 0x85:
		return table['.'-32]
	case c >= 0xC0: // accented letters are as wide as the plain ones
		return 667
	case c == 0xB0:
		return 400
	}
	return 278
}
