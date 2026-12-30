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

func TestLevelForXP(t *testing.T) {
	cases := []struct {
		level, xp, want int
		why             string
	}{
		{1, 0, 1, "no XP"},
		{1, 99, 1, "one short of level 2"},
		{1, 100, 2, "exactly level 2"},
		{1, 300, 3, "crosses two thresholds in one award"},
		{1, 1499, 5, "1500 is level 6"},
		{1, 1500, 6, "four thresholds at once"},
		{2, 100, 2, "already level 2, nothing new"},
		{3, 50, 3, "XP lowered below the threshold keeps the level"},
	}
	for _, c := range cases {
		if got := LevelForXP(c.level, c.xp); got != c.want {
			t.Errorf("%s: LevelForXP(%d, %d) = %d, want %d", c.why, c.level, c.xp, got, c.want)
		}
	}
}
