package ai

import "testing"

func TestAppendSummary(t *testing.T) {
	tests := []struct {
		name    string
		current string
		chapter string
		want    string
		wantErr bool
	}{
		{name: "empty chapter", current: "Old.", chapter: "", wantErr: true},
		{name: "whitespace chapter", current: "Old.", chapter: " \n\n\t", wantErr: true},
		{name: "first pass has no leading blank line", current: "", chapter: "It began.", want: "It began."},
		{name: "blank existing summary counts as empty", current: "\n\n", chapter: "It began.", want: "It began."},
		{name: "appends after existing", current: "Old.", chapter: "  New.\n\nMore.  ", want: "Old.\n\nNew.\n\nMore."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := appendSummary(tt.current, tt.chapter)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
