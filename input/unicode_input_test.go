package input

import (
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestUnicodeKeyDecoder(t *testing.T) {
	decoder := &UnicodeKeyDecoder{}
	if event, invalid := decoder.Decode(tcell.NewEventKey(tcell.KeyRune, 0xD83D, 0)); event != nil || invalid {
		t.Fatal("expected high surrogate to be held")
	}
	event, invalid := decoder.Decode(tcell.NewEventKey(tcell.KeyRune, 0xDE00, 0))
	if invalid || event == nil || event.Rune() != '😀' {
		t.Fatalf("expected decoded emoji, got %v, invalid=%v", event, invalid)
	}
	if event, invalid := decoder.Decode(tcell.NewEventKey(tcell.KeyRune, 0xDE00, 0)); event != nil || !invalid {
		t.Fatal("expected unmatched low surrogate to be rejected")
	}
	decoder.Decode(tcell.NewEventKey(tcell.KeyRune, 0xD83D, 0))
	event, invalid = decoder.Decode(tcell.NewEventKey(tcell.KeyRune, 'x', 0))
	if !invalid || event == nil || event.Rune() != 'x' {
		t.Fatal("expected interrupted pair to be reported without losing the next key")
	}
}
