package game

import (
	"encoding/json"
	"errors"
	"slices"
)

// Boards are persisted once per turn and observed by each game server
// in the room. Use a byte per cell and two bits per mark when dense. JSON's
// byte-slice representation distinguishes these from the old arrays/maps.
// The packed board itself is private to storage. Compact public reveals
// share only the stable owner codes, never the raw tile values or marks.
const packedV1 byte = 1

var packedOwners = [...]string{"", "start", "auto", "p1", "p2", "p3", "p4"}
var packedMarks = [...]string{"", MarkFlag, MarkQuestion, markHit}

// Keep the storage index while playing. A 100 × 100 board then holds no
// per-tile string pointers. Convert back to names only for visible cells
// and for the original JSON array format.
type cellOpener uint8

func openerFor(id string) cellOpener {
	return cellOpener(slices.Index(packedOwners[:], id))
}

func (o cellOpener) valid() bool { return int(o) < len(packedOwners) }

func (o cellOpener) MarshalText() ([]byte, error) {
	if !o.valid() {
		return nil, errors.New("invalid board opener")
	}
	return []byte(packedOwners[o]), nil
}

func (o *cellOpener) UnmarshalText(text []byte) error {
	v := openerFor(string(text))
	if !v.valid() {
		return errors.New("invalid board opener")
	}
	*o = v
	return nil
}

type boardCells []Cell
type cellMarks map[int]string

func (b boardCells) MarshalJSON() ([]byte, error) {
	if len(b) == 0 {
		return json.Marshal([]Cell(b))
	}
	data := make([]byte, len(b)+1)
	data[0] = packedV1
	for i, c := range b {
		if !c.Opener.valid() || c.Value < 0 || c.Value > 8 {
			return nil, errors.New("invalid board cell")
		}
		// Bits 0–3 count adjacent mines, bit 4 denotes a mine, 5–7 the opener.
		data[i+1] = byte(c.Value) | byte(c.Opener)<<5
		if c.Mine {
			data[i+1] |= 0x10
		}
	}
	return json.Marshal(data)
}

func (b *boardCells) UnmarshalJSON(src []byte) error {
	if len(src) == 0 || src[0] != '"' {
		return json.Unmarshal(src, (*[]Cell)(b))
	}
	var data []byte
	if err := json.Unmarshal(src, &data); err != nil {
		return err
	}
	if len(data) < 2 || len(data) > 1+maxCells || data[0] != packedV1 {
		return errors.New("invalid packed board")
	}
	out := make(boardCells, len(data)-1)
	for i, v := range data[1:] {
		owner, value := cellOpener(v>>5), int8(v&15)
		if !owner.valid() || value > 8 {
			return errors.New("invalid packed cell")
		}
		out[i] = Cell{Value: value, Mine: v&0x10 != 0, Opener: owner}
	}
	*b = out
	return nil
}

func (m cellMarks) MarshalJSON() ([]byte, error) {
	if len(m) < 200 {
		return json.Marshal(map[int]string(m))
	}
	last := 0
	for i := range m {
		if i < 0 || i >= maxCells {
			return nil, errors.New("invalid mark coordinate")
		}
		last = max(last, i)
	}
	data := make([]byte, 2+last/4)
	data[0] = packedV1
	for i, state := range m {
		value := slices.Index(packedMarks[:], state)
		if value < 1 {
			return nil, errors.New("invalid private mark")
		}
		data[1+i/4] |= byte(value) << ((i % 4) * 2)
	}
	return json.Marshal(data)
}

func (m *cellMarks) UnmarshalJSON(src []byte) error {
	if len(src) == 0 || src[0] != '"' {
		return json.Unmarshal(src, (*map[int]string)(m))
	}
	var data []byte
	if err := json.Unmarshal(src, &data); err != nil {
		return err
	}
	if len(data) < 2 || len(data) > 1+maxCells/4 || data[0] != packedV1 {
		return errors.New("invalid packed marks")
	}
	out := make(cellMarks)
	for i, v := range data[1:] {
		for j := 0; v > 0; j++ {
			if v&3 != 0 {
				out[4*i+j] = packedMarks[v&3]
			}
			v >>= 2
		}
	}
	*m = out
	return nil
}
