package main

import (
	"image"
	"math"
	"slices"
	"strconv"
	"strings"
)

type shareRow struct {
	y float64

	part part // without the share
	sure []float64
	box  image.Rectangle // of its quality
	may  map[float64]int // what the share may be, and how often it was read so
}

func exact(sum float64) bool { return math.Abs(sum-100) < 0.035 }

func total(parts []part) (sum float64) {
	for _, p := range parts {
		sum += p.Percent
	}
	return sum
}

// panelShares finds the rows, also those without a readable share.
func panelShares(words wordList, p panelPlace) []shareRow {
	var rows []shareRow
	names := p.Left + p.Row*3 // left of it are the shares
	inside := func(w ocrWord) bool {
		return w.cy() >= p.MassY+2.5*p.Row && w.cy() <= p.Bottom && w.X >= p.Left && w.X <= p.Right
	}
	add := func(y, h, from float64) (shareRow, bool) {
		rest := words.row(y, h, from, p.Right)
		r := shareRow{y: y, part: part{Quality: -1}, may: map[float64]int{}}
		if n := len(rest); n > 0 {
			if q, ok := parseNumber(rest[n-1].Text); ok && q <= 1000 && rest[n-1].X > p.Left+p.Row*5 {
				r.part.Quality, r.box = int(q), rest[n-1].rect()
				rest = rest[:n-1]
			}
		}
		low := p.Row
		for _, x := range words.row(y, h, from, p.Right) {
			if x.H > p.Row*0.35 && x.H < low {
				low, r.y = x.H, x.cy()
			}
		}
		if len(rest) == 0 {
			return r, false
		}
		r.part.Name = readMineral(rest.text())
		if r.part.Name == "INERT MATERIALS" {
			r.part.Quality = 0
		}
		return r, true
	}
	for _, w := range words {
		if percent, ok := parsePercent(w.Text); ok && inside(w) {
			if r, ok := add(w.cy(), w.H*0.8, w.X+w.W); ok {
				r.sure = []float64{percent}
				r.hears(w.Text)
				rows = append(rows, r)
			}
		}
	}
	// The other rows are known by a name of an ore under COMPOSITION.
	for _, w := range words {
		if !inside(w) || w.X < names || w.cy() < p.MassY+5*p.Row {
			continue
		}
		y := w.cy()
		if slices.ContainsFunc(rows, func(r shareRow) bool { return math.Abs(r.y-y) < p.Row*0.5 }) {
			continue
		}
		r, ok := add(y, p.Row*0.36, names)
		if _, known := mineralName(r.part.Name); !ok || !known {
			continue
		}
		for _, x := range words.row(y, p.Row*0.5, p.Left-p.Row, names+p.Row*0.5) {
			r.hears(x.Text)
		}
		rows = append(rows, r)
	}
	slices.SortStableFunc(rows, func(a, b shareRow) int { return int(math.Copysign(1, a.y-b.y)) })
	return rows
}

func (r *shareRow) hears(text string) {
	if i := strings.IndexByte(text, '%'); i > 0 {
		text = text[:i]
	}
	if whole, rest, ok := strings.Cut(likeDigits.Replace(text), "."); ok && len(rest) > 0 { // what follows is a "%" misread
		if v, ok := parseNumber(whole + "." + rest[:min(2, len(rest))]); ok && v > 0 && v <= 100 {
			r.may[math.Round(v*100)/100]++
			if len(rest) != 1 {
				return
			}
		}
	}
	if _, ok := parseNumber(strings.Map(func(c rune) rune {
		if strings.ContainsRune(":;'`", c) {
			return '.'
		}
		return c
	}, text)); !ok {
		return
	}
	var digits []byte
	for _, c := range []byte(likeDigits.Replace(text)) {
		if c >= '0' && c <= '9' {
			digits = append(digits, c)
		}
	}
	take := func(d []byte) {
		if len(d) < 3 || len(d) > 4 {
			return
		}
		v := 0
		for _, c := range d {
			v = v*10 + int(c-'0')
		}
		if v > 0 {
			r.may[float64(v)/100]++
		}
	}
	take(digits)
	if n := len(digits); n == 4 || n == 5 {
		take(slices.Concat(digits[:n-3], digits[n-2:])) // the point read as a digit
		take(digits[1:])                                // a splinter before the number
		take(digits[:n-1])                              // or behind it
	}
}

// joinRows puts together what two readings say of the same rows.
func joinRows(img *image.RGBA, a, b []shareRow, row float64) []shareRow {
	for _, y := range b {
		i := slices.IndexFunc(a, func(x shareRow) bool { return math.Abs(x.y-y.y) < row*0.5 })
		if i < 0 {
			a = append(a, y)
			continue
		}
		x := &a[i]
		if len(x.sure) == 0 {
			x.sure = y.sure
		}
		for v, n := range y.may {
			x.may[v] += n
		}
		if _, ok := mineralName(x.part.Name); !ok {
			x.part.Name = y.part.Name
		}
		if x.part.Quality < 0 {
			x.part.Quality = y.part.Quality
		} else if q := y.part.Quality; q >= 0 && q != x.part.Quality { // 385 or 305: the samples of the digits decide
			if n, ok := readPanelNumber(img, y.box); ok && n == strconv.Itoa(q) {
				x.part.Quality = q
			}
		}
	}
	slices.SortStableFunc(a, func(x, y shareRow) int { return int(math.Copysign(1, x.y-y.y)) })
	return a
}

func addUp(rows []shareRow) ([]part, bool) {
	if len(rows) < 2 || len(rows) > 8 {
		return nil, false
	}
	var best []float64
	most, equal := 0, false
	chosen := make([]float64, len(rows))
	steps := 0
	var try func(i int, sum float64, votes int)
	try = func(i int, sum float64, votes int) {
		if steps++; steps > 100000 || sum > 100.035 {
			return
		}
		if i == len(rows) {
			if exact(sum) {
				if votes > most {
					best, most, equal = slices.Clone(chosen), votes, false
				} else if votes == most {
					equal = true
				}
			}
			return
		}
		for v, n := range rows[i].may {
			chosen[i] = v
			try(i+1, sum+v, votes+n)
		}
	}
	try(0, 0, 0)
	if best == nil || equal || steps > 100000 {
		return nil, false
	}
	out := make([]part, len(rows))
	for i, r := range rows {
		out[i] = r.part
		out[i].Percent = best[i]
	}
	return out, true
}

func (s *screenReader) readShares(img *image.RGBA, p panelPlace, rows []shareRow) ([]part, bool) {
	if parts, ok := addUp(rows); ok || len(rows) < 2 {
		return parts, ok
	}
	for i := range rows {
		panelNumbers(img, boxOf(p, rows[i].y), func(text string, score float64) {
			if score > 0.6 {
				rows[i].hears(text)
			}
		})
	}
	if parts, ok := addUp(rows); ok {
		return parts, true
	}
	column := image.Rect(int(p.Left), int(rows[0].y-p.Row*0.6), int(p.Left+p.Row*3.3), int(rows[len(rows)-1].y+p.Row*0.6))
	for _, k := range []int{3, 4} {
		for _, plain := range []bool{false, true} {
			words, err := s.words(img, column, k, plain)
			if err != nil {
				return nil, false
			}
			for _, w := range words {
				for i := range rows {
					if math.Abs(rows[i].y-w.cy()) < p.Row*0.4 {
						rows[i].hears(w.Text)
					}
				}
			}
			if parts, ok := addUp(rows); ok {
				return parts, true
			}
		}
	}
	return nil, false
}

const rowStep, firstRow = 0.78, 7.7

func withLost(rows []shareRow, p panelPlace) []shareRow {
	step := p.Row * rowStep
	last := p.MassY + p.Row*firstRow - step
	var out []shareRow
	for _, r := range rows {
		for n := math.Round((r.y-last)/step - 0.2); n > 1; n-- {
			out = append(out, shareRow{y: r.y - (n-1)*step, part: part{Quality: -1}, may: map[float64]int{}})
		}
		out, last = append(out, r), r.y
	}
	return out
}

func guessShares(rows []shareRow) ([]part, bool) {
	out := make([]part, len(rows))
	read := false
	for i, r := range rows {
		out[i] = r.part
		if len(r.sure) > 0 {
			out[i].Percent, read = r.sure[0], true
		} else {
			out[i].About = true
		}
	}
	return out, read && len(out) > 0 && out[len(out)-1].Name == "INERT MATERIALS" && shareOut(out)
}

// shareOut divides the rest among the shares that are not read.
func shareOut(parts []part) bool {
	rest, n := 100.0, 0
	for _, p := range parts {
		if p.About {
			n++
		} else {
			rest -= p.Percent
		}
	}
	if n == 0 || rest < 0.01*float64(n) {
		return false
	}
	for i := range parts {
		if parts[i].About {
			parts[i].Percent = math.Round(rest/float64(n)*100) / 100
		}
	}
	return true
}

// boxOf is where the share of a row is printed.
func boxOf(p panelPlace, y float64) image.Rectangle {
	return image.Rect(int(p.Left+p.Row*0.7), int(math.Round(y-p.Row*0.23)), int(p.Left+p.Row*2.9), int(math.Round(y+p.Row*0.23)))
}
