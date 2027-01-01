package ai

import "testing"

func TestToolSetsForPermanentChanges(t *testing.T) {
	offered := func(mode GameMode) map[string]bool {
		names := map[string]bool{}
		for _, tool := range GetToolDefinitions(mode) {
			names[tool.Function.Name] = true
		}
		return names
	}
	cases := []struct {
		mode GameMode
		tool string
		want bool
	}{
		{ModeNarrative, "update_character", false},
		{ModeCombat, "update_character", false},
		{ModeCharacterCreation, "update_character", true},
		{ModeNarrative, "allocate_stat_points", true},
		{ModeNarrative, "invest_talent_points", true},
		{ModeNarrative, "apply_story_change", true},
		{ModeCharacterCreation, "allocate_stat_points", true},
		{ModeCharacterCreation, "invest_talent_points", true},
		{ModeCharacterCreation, "apply_story_change", false},
		{ModeCombat, "allocate_stat_points", false},
		{ModeCombat, "invest_talent_points", false},
		{ModeCombat, "apply_story_change", false},
	}
	for _, c := range cases {
		if got := offered(c.mode)[c.tool]; got != c.want {
			t.Errorf("%s offered in %s: %v, want %v", c.tool, c.mode, got, c.want)
		}
	}
	// every offered tool has a handler
	d := NewDispatcher(nil, nil, [16]byte{})
	for _, mode := range []GameMode{ModeNarrative, ModeCombat, ModeCharacterCreation} {
		for name := range offered(mode) {
			if _, err := d.ExecuteToolCall(t.Context(), ToolCall{Function: ToolFunction{Name: name, Arguments: "not json"}}); err != nil && err.Error() == "unknown tool: "+name {
				t.Errorf("%s has no handler", name)
			}
		}
	}
}
