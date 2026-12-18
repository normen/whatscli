package input

import (
	"sort"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/kyokomi/emoji/v2"
	"github.com/rivo/tview"
)

type emojiEntry struct {
	name  string
	value string
}

func emojiEntries(query string) []emojiEntry {
	query = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(query), " ", "_"))
	entries := make([]emojiEntry, 0)
	for name, value := range emoji.CodeMap() {
		if strings.Contains(strings.ToLower(name), query) {
			entries = append(entries, emojiEntry{name: name, value: value})
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].name < entries[j].name })
	return entries
}

func InsertText(input *tview.InputField, text string) {
	handler := input.InputHandler()
	for _, r := range text {
		handler(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone), func(tview.Primitive) {})
	}
}

func NewEmojiPicker(setFocus func(tview.Primitive), onSelect func(string), onCancel func()) (*tview.Flex, *tview.InputField) {
	search := tview.NewInputField().SetLabel("Search emoji: ")
	list := tview.NewList().ShowSecondaryText(false)
	var entries []emojiEntry
	selectEmoji := func() {
		index := list.GetCurrentItem()
		if index < 0 || index >= len(entries) {
			return
		}
		onSelect(entries[index].value)
	}
	search.SetChangedFunc(func(query string) {
		entries = emojiEntries(query)
		list.Clear()
		for _, entry := range entries {
			list.AddItem(entry.value+"  "+entry.name, "", 0, nil)
		}
	})
	search.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyEscape:
			onCancel()
			return nil
		case tcell.KeyDown, tcell.KeyTab:
			if len(entries) > 0 {
				setFocus(list)
			}
			return nil
		case tcell.KeyEnter:
			selectEmoji()
			return nil
		}
		return event
	})
	list.SetSelectedFunc(func(int, string, string, rune) { selectEmoji() })
	list.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Key() {
		case tcell.KeyEscape:
			onCancel()
			return nil
		case tcell.KeyTab:
			setFocus(search)
			return nil
		}
		return event
	})
	search.SetText("")
	layout := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(search, 1, 0, true).
		AddItem(tview.NewTextView().SetText("Enter: insert  |  Down/Tab: results  |  Esc: cancel"), 1, 0, false).
		AddItem(list, 0, 1, false)
	return layout, search
}
