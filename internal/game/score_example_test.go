//go:build mmsdocs

package game

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"testing"
	"time"
)

// The offline example ships its own JavaScript to work without a running
// game. Opt in to this comparison so the normal test suite needs no Node.js.
func TestDocumentedScores(t *testing.T) {
	page, err := os.ReadFile("../../docs/tools/score.html")
	must(t, err)
	_, source, ok := bytes.Cut(page, []byte(`<script id="scoring">`))
	code, _, closed := bytes.Cut(source, []byte("</script>"))
	if !ok || !closed {
		t.Fatal("missing scoring script")
	}
	const sample = `
const values = [];
for (const hard of [false, true]) {
  for (let cells = 1; cells <= 40; cells++) {
    for (let combo = 0; combo <= 5; combo++) {
      for (let t = 0; t <= (hard ? 79 : 120); t++) {
        values.push(score(hard, cells, combo, t).gain);
      }
    }
  }
}
process.stdout.write(JSON.stringify(values));
`
	cmd := exec.CommandContext(t.Context(), "node", "-")
	cmd.Stdin = bytes.NewReader(append(code, sample...))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("score example failed: %v\n%s", err, out)
	}
	var values []float64
	must(t, json.Unmarshal(out, &values))
	i := 0
	for _, mode := range []string{Normal, Hardcore} {
		r := table(t, mode, 2)
		end := 12 * time.Second
		if mode == Hardcore {
			end = r.Config.IdleAfter - 100*time.Millisecond
		}
		for cells := 1; cells <= 40; cells++ {
			for combo := 0; combo <= 5; combo++ {
				for elapsed := time.Duration(0); elapsed <= end; elapsed += 100 * time.Millisecond {
					p := new(seat)
					p.Combo = combo
					want := r.awardOpen(r.LastAction.Add(elapsed), p, cells)
					if i >= len(values) {
						t.Fatalf("missing result at example %d", i)
					}
					if got := values[i]; got != want {
						t.Fatalf("%s, %d tiles, combo %d, %v: example %.1f, server %.1f", mode, cells, combo, elapsed, got, want)
					}
					i++
				}
			}
		}
	}
	if i != len(values) {
		t.Fatalf("unexpected examples after %d results", i)
	}
	t.Logf("compared %d move scores", i)
}
