package epubfile

import "testing"

func TestFilename(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		title string
		want  string
	}{
		{name: "forbidden characters", title: `A/B: "why?"`, want: "A B why.epub"},
		{name: "windows device", title: "con", want: "book con.epub"},
		{name: "nothing left", title: "...", want: "book.epub"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := Filename(tt.title); got != tt.want {
				t.Errorf("Filename(%q) = %q, want %q", tt.title, got, tt.want)
			}
		})
	}
}
