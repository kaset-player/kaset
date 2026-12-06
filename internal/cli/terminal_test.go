package cli

import "testing"

func TestTerminalTextRemovesControlCharacters(t *testing.T) {
	value := "Şarkı\x1b\x07\u009d\u202e\nİkinci"
	if got := terminalText(value, false); got != "Şarkı     İkinci" {
		t.Fatalf("one line: %q", got)
	}
	if got := terminalText(value, true); got != "Şarkı    \nİkinci" {
		t.Fatalf("multiline: %q", got)
	}
}
