package ui

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func HighlightFocusedPane(screen tcell.Screen, panes ...tview.Primitive) {
	for _, pane := range panes {
		if !pane.HasFocus() {
			continue
		}
		x, y, width, height := pane.GetRect()
		if width <= 0 || height <= 0 {
			return
		}
		screenWidth, screenHeight := screen.Size()
		colorBorder := func(x, y int) {
			if x < 0 || y < 0 || x >= screenWidth || y >= screenHeight {
				return
			}
			char, combining, style, _ := screen.GetContent(x, y)
			if char >= '\u2500' && char <= '\u257f' {
				screen.SetContent(x, y, char, combining, style.Foreground(tcell.ColorAqua))
			}
		}
		for col := x - 1; col <= x+width; col++ {
			colorBorder(col, y-1)
			colorBorder(col, y+height)
		}
		for row := y; row < y+height; row++ {
			colorBorder(x-1, row)
			colorBorder(x+width, row)
		}
		return
	}
}
