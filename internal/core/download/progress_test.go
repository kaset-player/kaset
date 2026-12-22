package download

import (
	"slices"
	"testing"
)

func TestProgressOutputSeparatesSplitLines(t *testing.T) {
	var seen []string
	out := &progressOutput{report: func(progress string) { seen = append(seen, progress) }}
	for _, input := range []string{"__KASET_", "PROGRESS__: 17%\n__KASET_PROGRESS__: 100%\n", "{\"id\":\"video\"}\n"} {
		if _, err := out.Write([]byte(input)); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(seen, []string{"17%", "100%"}) || out.result.String() != "{\"id\":\"video\"}\n" {
		t.Fatalf("progress=%v output=%q", seen, out.result.String())
	}
}
