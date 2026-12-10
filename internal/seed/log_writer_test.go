package seed

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestLockedWriterConcurrentWrites(t *testing.T) {
	var buf bytes.Buffer
	w := &lockedWriter{w: &buf}
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				fmt.Fprintf(w, "g%d-line-%03d\n", g, i)
			}
		}(g)
	}
	for i := 0; i < 50; i++ {
		fmt.Fprintf(w, "main-line-%03d\n", i)
	}
	wg.Wait()
	lines := strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n")
	if len(lines) != 450 {
		t.Fatalf("lines = %d, want 450", len(lines))
	}
	counts := map[string]int{}
	for _, line := range lines {
		counts[line]++
	}
	for g := 0; g < 8; g++ {
		for i := 0; i < 50; i++ {
			line := fmt.Sprintf("g%d-line-%03d", g, i)
			if counts[line] != 1 {
				t.Fatalf("line %q count = %d, want 1", line, counts[line])
			}
		}
	}
	for i := 0; i < 50; i++ {
		line := fmt.Sprintf("main-line-%03d", i)
		if counts[line] != 1 {
			t.Fatalf("line %q count = %d, want 1", line, counts[line])
		}
	}
}
