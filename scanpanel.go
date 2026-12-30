package main

import (
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Turns the words recognised on the screen into the scanner's data.

// part is one row of the rock's composition.
type part struct {
	Percent float64 `json:"percent"`
	Name    string  `json:"name"`
	Quality int     `json:"quality"`
	About   bool    `json:"about,omitempty"` // the share is not read yet, only what the others leave
}

type scanResult struct {
	Name        string  `json:"name"`
	Mass        float64 `json:"mass"`
	Resistance  float64 `json:"resistance"`
	Instability float64 `json:"instability"`
	SCU         float64 `json:"scu"`
	Parts       []part  `json:"parts"`

	Extraction bool `json:"extraction,omitempty"` // a piece small enough to be sucked in
}

// complete tells whether the composition adds up to 100 %.
func (s scanResult) complete() bool {
	about := slices.ContainsFunc(s.Parts, func(p part) bool { return p.About })
	return len(s.Parts) > 0 && !about && math.Abs(total(s.Parts)-100) < 0.15
}

func editDistance(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(a); i++ {
		diagonal := row[0]
		row[0] = i
		for j := 1; j <= len(b); j++ {
			cost := diagonal
			if a[i-1] != b[j-1] {
				cost++
			}
			diagonal = row[j]
			row[j] = min(cost, row[j]+1, row[j-1]+1)
		}
	}
	return row[len(b)]
}

var likeDigits = strings.NewReplacer("Ø", "0", "ø", "0", "O", "0", "o", "0", "D", "0", "Q", "0", "@", "0",
	"l", "1", "I", "1", "i", "1", "|", "1", "S", "5", "s", "5", "B", "8", "Z", "2", "z", "2", "ß", "8", "g", "9", "G", "6", ",", ".")

var numberPattern = regexp.MustCompile(`^\d+(\.\d+)?$`)

func parseNumber(s string) (float64, bool) {
	s = strings.Trim(strings.TrimSpace(s), ":;•.,'`*_-~<>◄◀()[]")
	digits, runes := 0, 0
	for _, r := range s {
		runes++
		if r >= '0' && r <= '9' {
			digits++
		}
	}
	if digits == 0 || digits*3 < runes {
		return 0, false
	}
	s = likeDigits.Replace(s)
	if !numberPattern.MatchString(s) {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil
}

func parsePercent(s string) (float64, bool) {
	i := strings.IndexByte(s, '%')
	if i <= 0 {
		return 0, false
	}
	v, ok := parseNumber(s[:i])
	return v, ok && v <= 100
}

func sameWord(s, want string) bool {
	s = strings.ToUpper(strings.Trim(s, ":;.,• -_~*'\"“”‘’"))
	return editDistance(s, want)*4 <= len(want)
}

type wordList []ocrWord

func (w wordList) find(want string) []ocrWord {
	var out []ocrWord
	for _, x := range w {
		if sameWord(x.Text, want) {
			out = append(out, x)
		}
	}
	return out
}

func (w wordList) row(y, tolerance, left, right float64) wordList {
	var out wordList
	for _, x := range w {
		if math.Abs(x.cy()-y) <= tolerance && x.X >= left && x.X+x.W <= right {
			out = append(out, x)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].X < out[j].X })
	return out
}

func (w wordList) text() string {
	s := make([]string, len(w))
	for i, x := range w {
		s[i] = x.Text
	}
	return strings.Join(s, " ")
}

// panelPlace is where the panel stands and how large its rows are.
type panelPlace struct {
	Left, Top, Right, Bottom float64
	Row                      float64 // distance between MASS and RESISTANCE
	MassY                    float64
}

func findPanel(words wordList) (panelPlace, bool) {
	mass, resistance, instability := words.find("MASS"), words.find("RESISTANCE"), words.find("INSTABILITY")
	for _, r := range resistance {
		for _, i := range instability {
			row := i.cy() - r.cy()
			if row < r.H*1.2 || row > r.H*3.5 || math.Abs(i.X-r.X) > row {
				continue
			}
			massSeen := false
			for _, m := range mass {
				if math.Abs(r.cy()-m.cy()-row) < row*0.35 && math.Abs(m.X-r.X) < row {
					massSeen = true
				}
			}
			titleSeen := false
			for _, t := range words.find("RESULTS") {
				if d := r.cy() - t.cy(); d > row*2 && d < row*6 && math.Abs(t.X-r.X) < row*5 {
					titleSeen = true
				}
			}
			if !massSeen && !titleSeen {
				continue
			}
			rows := []float64{row, r.W / 3.5, i.W / 3.5}
			for _, m := range mass {
				if d := r.cy() - m.cy(); d > r.H && d < row*2 && math.Abs(m.X-r.X) < row {
					rows = append(rows, d)
				}
			}
			slices.Sort(rows)
			row = (rows[(len(rows)-1)/2] + rows[len(rows)/2]) / 2
			// The panel hangs in the cockpit and may be a little skewed.
			return panelPlace{Left: r.X - row*0.8, Top: r.cy() - row*5, Right: r.X + row*9.6, Bottom: r.cy() + row*14, Row: row, MassY: r.cy() - row}, true
		}
	}
	return panelPlace{}, false
}

// parsePanel reads the values. Missing ones stay -1.
func parsePanel(words wordList, p panelPlace) scanResult {
	s := scanResult{Mass: -1, Resistance: -1, Instability: -1, SCU: -1}
	half := p.Row * 0.42
	value := func(y float64) wordList {
		row := words.row(y, half, p.Left, p.Right)
		var best wordList
		for i := len(row) - 1; i >= 0 && row[i].X+row[i].W > p.Left+p.Row*8.2; i-- {
			if _, isNumber := parseNumber(strings.TrimSuffix(row[i].Text, "%")); isNumber {
				if best == nil || len(row[i].Text) > len(best[0].Text) { // the arrow after a value may look like a 4
					best = row[i:]
				}
			}
		}
		return best
	}
	if v := value(p.MassY); len(v) > 0 {
		if n, ok := parseNumber(v[0].Text); ok && n >= 1 {
			s.Mass = n
		}
	}
	if v := value(p.MassY + p.Row); len(v) > 0 {
		if n, ok := parseNumber(strings.TrimSuffix(v[0].Text, "%")); ok && n <= 100 {
			s.Resistance = n
		}
	}
	if v := value(p.MassY + 2*p.Row); len(v) > 0 {
		if n, ok := parseNumber(v[0].Text); ok {
			s.Instability = n
		}
	}
	if name, known := mineralName(words.row(p.MassY-p.Row, half, p.Left, p.Right).text()); known {
		s.Name = name
	}
	below := p.MassY + 2.5*p.Row
	for _, w := range words {
		if w.cy() < below || w.cy() > p.Bottom || w.X < p.Left || w.X > p.Right {
			continue
		}
		if sameWord(w.Text, "EXTRACTION") && w.cy() < p.MassY+4*p.Row {
			s.Extraction = true
			continue
		}
		if n := len(w.Text) - 3; n > 0 && s.SCU < 0 && strings.EqualFold(w.Text[n:], "SCU") { // both in one word
			if v, ok := parseNumber(w.Text[:n]); ok {
				s.SCU = v
			}
			continue
		}
		if sameWord(w.Text, "SCU") && s.SCU < 0 {
			row := words.row(w.cy(), half, p.Left, w.X+1)
			for i := len(row) - 1; i >= 0; i-- {
				if n, ok := parseNumber(row[i].Text); ok {
					s.SCU = n
					break
				}
			}
		}
	}
	for _, r := range panelShares(words, p) {
		if len(r.sure) > 0 {
			r.part.Percent = r.sure[0]
			s.Parts = append(s.Parts, r.part)
		}
	}
	if s.Name == "" && len(s.Parts) > 0 && s.Parts[0].Name != "INERT MATERIALS" {
		s.Name = s.Parts[0].Name // the panel is titled after the first row
	}
	return s
}

type marker struct {
	Name     string
	Distance float64 // metres
	Error    float64 // half of the last printed digit
	X, Y     float64
	Off      *[2]float64 // degrees right and up of the crosshair
}

var distancePattern = regexp.MustCompile(`^(\d+(?:\.\d+)?)(km|m)$`)

func parseDistance(s string) (metres, step float64, ok bool) {
	s = strings.ToLower(strings.Trim(s, " :•"))
	for _, unit := range []string{"km", "m"} {
		if body, found := strings.CutSuffix(s, unit); found {
			s = likeDigits.Replace(body) + unit
			break
		}
	}
	m := distancePattern.FindStringSubmatch(s)
	if m == nil {
		return 0, 0, false
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0, 0, false
	}
	step = 1
	if i := strings.IndexByte(m[1], '.'); i >= 0 {
		step = math.Pow(10, float64(-(len(m[1]) - i - 1)))
	}
	if m[2] == "km" {
		v, step = v*1000, step*1000
	}
	return v, step / 2, true
}

func findMarkers(words wordList) []marker {
	var out []marker
	for i, w := range words {
		text := w.Text
		// "221.3 m" may come as two words.
		if i+1 < len(words) && (words[i+1].Text == "m" || words[i+1].Text == "km") && math.Abs(words[i+1].cy()-w.cy()) < w.H {
			text += words[i+1].Text
		}
		d, e, ok := parseDistance(text)
		if !ok {
			continue
		}
		var name wordList
		for _, n := range words {
			dy := w.cy() - n.cy()
			if dy > w.H*0.9 && dy < w.H*3.2 && n.X < w.X+w.W+w.H*8 && n.X+n.W > w.X-w.H*8 {
				name = append(name, n)
			}
		}
		sort.Slice(name, func(a, b int) bool { return name[a].X < name[b].X })
		out = append(out, marker{name.text(), d, e, w.cx(), w.cy(), nil})
	}
	return out
}

func rockMarker(markers []marker, name string, cx, cy, reach float64) (marker, bool) {
	best, found, bestScore := marker{}, false, math.Inf(1)
	key := mineralKey(name)
	for _, m := range markers {
		off := math.Hypot(m.X-cx, m.Y-cy)
		if off > reach/2 || m.Distance > 20000 { // farther off it is the rock beside this one
			continue
		}
		score := off
		// The name is drawn over the rock and is often read only in part.
		if key != "" && partlySame(m.Name, key) {
			score -= reach
		}
		if score < bestScore {
			best, found, bestScore = m, true, score
		}
	}
	// Without a matching name only a marker right in the middle counts.
	if found && bestScore > reach*0.45 {
		return marker{}, false
	}
	return best, found
}

func partlySame(read, key string) bool {
	read = strings.ToUpper(read)
	for _, w := range strings.Fields(read) {
		w = strings.Trim(w, "().,:")
		if len(w) >= 3 && (strings.Contains(key, w) || editDistance(w, key)*3 <= len(key)) {
			return true
		}
		for n := 4; n < len(w); n++ {
			if strings.Contains(key, w[:n]) && n*2 >= len(key) {
				return true
			}
		}
	}
	return false
}
