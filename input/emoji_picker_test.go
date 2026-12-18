package input

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func TestEmojiSearch(t *testing.T) {
	entries := emojiEntries("thumbs up")
	found := false
	for _, entry := range entries {
		if entry.value == "👍" {
			found = true
		}
	}
	if !found {
		t.Fatal("search did not return the thumbs-up emoji")
	}
	if len(emojiEntries("no_such_emoji_zzzz")) != 0 {
		t.Fatal("expected no matches")
	}
}

func TestEmojiInsertionAtCursor(t *testing.T) {
	field := tview.NewInputField()
	var changed string
	field.SetChangedFunc(func(value string) { changed = value })
	field.SetText("hello world")
	field.InputHandler()(tcell.NewEventKey(tcell.KeyHome, 0, tcell.ModNone), func(tview.Primitive) {})
	for i := 0; i < len("hello "); i++ {
		field.InputHandler()(tcell.NewEventKey(tcell.KeyRight, 0, tcell.ModNone), func(tview.Primitive) {})
	}
	InsertText(field, "👩‍💻")
	want := "hello 👩‍💻world"
	if got := field.GetText(); got != want || changed != want {
		t.Fatalf("got %q and changed %q, want %q", got, changed, want)
	}
}

func TestEmojiPickerSelectAndCancel(t *testing.T) {
	var selected string
	var cancelled bool
	setFocus := func(tview.Primitive) {}
	_, search := NewEmojiPicker(setFocus, func(value string) { selected = value }, func() { cancelled = true })
	search.SetText("thumbs_up")
	search.InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone), setFocus)
	if !strings.HasPrefix(selected, "👍") {
		t.Fatalf("unexpected selection %q", selected)
	}
	search.InputHandler()(tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone), setFocus)
	if !cancelled {
		t.Fatal("expected cancel callback")
	}
}
