package game

import "testing"

func TestNextLevelXP(t *testing.T) {
	cases := map[int]int{1: 100, 2: 300, 3: 600, 5: 1500}
	for level, want := range cases {
		if got := NextLevelXP(level); got != want {
			t.Errorf("NextLevelXP(%d) = %d, want %d", level, got, want)
		}
	}
}
