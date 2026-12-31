package game

import (
	"crypto/rand"
	"math/big"
)

func randomIndex(n int) int {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		panic(err)
	}
	return int(v.Int64())
}

func (r *Room) neighbors(i int, visit func(int)) {
	w, h := r.Config.Width, r.Config.Height
	x, y := i%w, i/w
	for cy := max(0, y-1); cy <= min(h-1, y+1); cy++ {
		for cx := max(0, x-1); cx <= min(w-1, x+1); cx++ {
			if j := cy*w + cx; j != i {
				visit(j)
			}
		}
	}
}

// A very sparse board can clear itself on the opening flood. In that case
// reserve a safe corner behind a numbered border so a player still has a move.
func (r *Room) generateBoard() {
	c := r.Config
	center := (c.Height/2)*c.Width + c.Width/2
	for retry := false; ; retry = true {
		r.Board = make([]Cell, c.Width*c.Height)
		r.RevealedSafe = 0
		safe := func(i int) { r.Board[i].Opener = openerFor("start"); r.RevealedSafe++ }
		safe(center)
		r.neighbors(center, safe)
		candidates := make([]int, 0, len(r.Board)-9)
		for i, cell := range r.Board {
			if !cell.IsOpen() {
				candidates = append(candidates, i)
			}
		}
		place := func(index int) {
			r.Board[index].Mine = true
			r.neighbors(index, func(n int) { r.Board[n].Value++ })
		}
		mines := c.MineCount
		if retry {
			// At every supported size, row zero lies outside the central 3×3.
			place(1)
			candidates = candidates[2:]
			mines--
		}
		for i := 0; i < mines; i++ {
			j := i + randomIndex(len(candidates)-i)
			candidates[i], candidates[j] = candidates[j], candidates[i]
			place(candidates[i])
		}
		// Use the same expansion as a double click on a revealed empty cell.
		// No player receives credit and the opening does not consume time.
		r.flood([]int{center}, "start", nil, true)
		if r.RevealedSafe < r.safeTotal() {
			return
		}
	}
}

func (r *Room) open(i int, by string) {
	r.Board[i].Opener = openerFor(by)
	if !r.Board[i].Mine {
		r.RevealedSafe++
	}
	for _, p := range r.Players {
		delete(p.Marks, i)
	}
}

// Seeds of a number chord share one traversal. Expanding a zero also crosses
// previously opened zeros without crediting them twice or changing ownership.
func (r *Room) flood(seeds []int, by string, marks map[int]string, expandZero bool) int {
	// Indices fit in two bytes. Keep just the current and next layers of
	// the search, reusing their capacity as the opening spreads.
	const _ uint16 = maxCells - 1
	const initialCapacity = 64
	queue := make([]uint16, 0, initialCapacity)
	// An ordinary reveal marks its own progress by opening cells. Only
	// a traversal through existing zeros needs a separate visited bit.
	var seen []uint64
	if expandZero {
		seen = make([]uint64, (maxCells+63)/64)
	}
	opened := 0
	add := func(i int) {
		if expandZero {
			word, bit := i/64, uint64(1)<<(i%64)
			if seen[word]&bit != 0 {
				return
			}
			seen[word] |= bit
		}
		cell := r.Board[i]
		if cell.Mine || (!expandZero && cell.IsOpen()) || marks[i] == MarkFlag {
			return
		}
		if !cell.IsOpen() {
			r.open(i, by)
			opened++
		}
		if cell.Value == 0 {
			queue = append(queue, uint16(i))
		}
	}
	for _, i := range seeds {
		add(i)
	}
	batch := make([]uint16, 0, initialCapacity)
	for len(queue) > 0 {
		batch, queue = queue, batch[:0]
		for _, i := range batch {
			r.neighbors(int(i), add)
		}
	}
	return opened
}

func (r *Room) chordTargets(i int, p *seat) ([]int, error) {
	base := r.Board[i]
	if !base.IsOpen() || base.Mine {
		return nil, rule("이미 열린 빈칸이나 숫자를 선택해 주세요.")
	}
	if base.Value == 0 {
		return []int{i}, nil
	}
	flags := 0
	var targets []int
	r.neighbors(i, func(n int) {
		cell := r.Board[n]
		switch {
		case cell.IsOpen() && cell.Mine, p.Marks[n] == markHit, p.Marks[n] == MarkFlag:
			flags++
		case !cell.IsOpen():
			targets = append(targets, n)
		}
	})
	if flags != int(base.Value) {
		return nil, rule("주변의 깃발과 확인된 지뢰의 합이 칸의 숫자와 같아야 해요.")
	}
	if len(targets) == 0 {
		return nil, rule("주변 칸을 이미 모두 열었어요.")
	}
	return targets, nil
}
