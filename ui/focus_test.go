package ui

import (
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func TestHighlightFollowsFocusedPane(t *testing.T) {
	screen := tcell.NewSimulationScreen("")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(80, 30)

	chats := tview.NewTreeView()
	messages := tview.NewTextView()
	pages := tview.NewPages().AddPage("messages", messages, true, true)
	field := tview.NewInputField()
	grid := tview.NewGrid().SetRows(0, 1).SetColumns(20, 0).SetBorders(true)
	grid.AddItem(chats, 0, 0, 1, 1, 0, 0, false)
	grid.AddItem(pages, 0, 1, 1, 1, 0, 0, false)
	grid.AddItem(field, 1, 1, 1, 1, 0, 0, false)
	grid.SetRect(0, 0, 80, 30)
	app := tview.NewApplication()

	for _, tc := range []struct {
		name  string
		focus tview.Primitive
		pane  tview.Primitive
	}{
		{"input", field, field},
		{"chats", chats, chats},
		{"messages", messages, pages},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app.SetFocus(tc.focus)
			grid.Draw(screen)
			HighlightFocusedPane(screen, chats, pages, field)
			x, y, width, height := tc.pane.GetRect()
			for _, pos := range [][2]int{
				{x, y - 1}, {x, y + height}, {x - 1, y}, {x + width, y},
			} {
				char, _, style, _ := screen.GetContent(pos[0], pos[1])
				fg, _, _ := style.Decompose()
				if fg != tcell.ColorAqua {
					t.Fatalf("border at %v (%q) is %v, want cyan", pos, char, fg)
				}
			}
		})
	}

	search := tview.NewInputField()
	picker := tview.NewFlex().AddItem(search, 0, 1, true)
	pages.AddAndSwitchToPage("picker", picker, true)
	app.SetFocus(search)
	grid.Draw(screen)
	HighlightFocusedPane(screen, chats, pages, field)
	x, y, _, _ := pages.GetRect()
	_, _, pickerStyle, _ := screen.GetContent(x, y-1)
	pickerFG, _, _ := pickerStyle.Decompose()
	if pickerFG != tcell.ColorAqua {
		t.Fatal("focused picker did not highlight the messages pane")
	}

	app.SetFocus(field)
	grid.Draw(screen)
	HighlightFocusedPane(screen, chats, pages, field)
	x, y, _, _ = chats.GetRect()
	_, _, style, _ := screen.GetContent(x-1, y)
	fg, _, _ := style.Decompose()
	if fg == tcell.ColorAqua {
		t.Fatal("unfocused chat border remained highlighted")
	}
}

func TestHighlightIgnoresClippedContent(t *testing.T) {
	screen := tcell.NewSimulationScreen("")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(5, 3)
	screen.Fill('x', tcell.StyleDefault.Foreground(tcell.ColorWhite))
	field := tview.NewInputField()
	field.SetRect(0, 0, 5, 3)
	tview.NewApplication().SetFocus(field)
	HighlightFocusedPane(screen, field)
	_, _, style, _ := screen.GetContent(0, 0)
	fg, _, _ := style.Decompose()
	if fg != tcell.ColorWhite {
		t.Fatal("highlight changed non-border content")
	}
}
