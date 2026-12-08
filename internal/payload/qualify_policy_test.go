package payload

import "testing"

func TestParallelQualifyForRels(t *testing.T) {
	tests := []struct {
		rels int
		want bool
	}{
		{rels: 4300, want: false},
		{rels: 10000, want: false},
		{rels: 10001, want: true},
		{rels: 60000, want: true},
	}
	for _, tt := range tests {
		if got := parallelQualifyForRels(tt.rels); got != tt.want {
			t.Fatalf("parallelQualifyForRels(%d) = %t, want %t", tt.rels, got, tt.want)
		}
	}
}
