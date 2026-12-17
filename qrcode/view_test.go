package qrcode

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	qr "github.com/skip2/go-qrcode"
)

func TestViewScalesAndPreservesQRModules(t *testing.T) {
	view, err := NewView("test QR code")
	if err != nil {
		t.Fatal(err)
	}
	screen := tcell.NewSimulationScreen("")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()

	size := len(view.bitmap)
	for _, scale := range []int{1, 2, 3} {
		width := size*scale + 6
		qrHeight := (size*scale + 1) / 2
		height := qrHeight + 5
		screen.SetSize(width, height)
		view.SetRect(0, 0, width, height)
		view.Draw(screen)

		startX := 1 + (width-2-size*scale)/2
		startY := 2 + (height-3-qrHeight)/2
		for row := 0; row < qrHeight; row++ {
			for col := 0; col < size*scale; col++ {
				char, _, style, _ := screen.GetContent(startX+col, startY+row)
				fg, bg, _ := style.Decompose()
				top := view.bitmap[row*2/scale][col/scale]
				bottom := row*2+1 < size*scale && view.bitmap[(row*2+1)/scale][col/scale]
				if char != '▀' || (fg == tcell.ColorBlack) != top || (bg == tcell.ColorBlack) != bottom {
					t.Fatalf("scale %d: incorrect module at (%d,%d)", scale, col, row)
				}
			}
		}
	}
}

func TestViewShowsWarningWhenTooSmallAndRedraws(t *testing.T) {
	view, err := NewView("test QR code")
	if err != nil {
		t.Fatal(err)
	}
	screen := tcell.NewSimulationScreen("")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()

	size := len(view.bitmap)
	screen.SetSize(size+1, size)
	view.SetRect(0, 0, size+1, size)
	view.Draw(screen)
	var warning strings.Builder
	for x := 1; x < size; x++ {
		char, _, _, _ := screen.GetContent(x, 2)
		warning.WriteRune(char)
	}
	if !strings.Contains(warning.String(), "QR code does not fit") {
		t.Fatalf("expected resize warning, got %q", warning.String())
	}

	screen.SetSize(size+2, (size+1)/2+3)
	view.SetRect(0, 0, size+2, (size+1)/2+3)
	view.Draw(screen)
	char, _, _, _ := screen.GetContent(1, 2)
	if char != '▀' {
		t.Fatalf("expected QR after resize, got %q", char)
	}
}

func TestWaitingViewDisplaysOutlinedPlaceholder(t *testing.T) {
	screen := tcell.NewSimulationScreen("")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(50, 12)
	view := NewWaitingView()
	view.SetRect(0, 0, 50, 12)
	view.Draw(screen)

	for _, corner := range []struct {
		x, y int
		want rune
	}{{0, 1, '┌'}, {49, 1, '┐'}, {0, 11, '└'}, {49, 11, '┘'}} {
		char, _, _, _ := screen.GetContent(corner.x, corner.y)
		if char != corner.want {
			t.Fatalf("corner at (%d,%d) = %q, want %q", corner.x, corner.y, char, corner.want)
		}
	}
	var line strings.Builder
	for x := 1; x < 49; x++ {
		char, _, _, _ := screen.GetContent(x, 6)
		line.WriteRune(char)
	}
	if !strings.Contains(line.String(), "QR code will appear here") {
		t.Fatalf("expected placeholder, got %q", line.String())
	}
}

func TestViewStaysInsideMessagesPane(t *testing.T) {
	view, err := NewView("test QR code")
	if err != nil {
		t.Fatal(err)
	}
	screen := tcell.NewSimulationScreen("")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	screen.SetSize(80, 30)
	screen.Fill('x', tcell.StyleDefault)
	view.SetRect(20, 3, 45, 22)
	view.Draw(screen)

	for y := 0; y < 30; y++ {
		for x := 0; x < 80; x++ {
			if x >= 20 && x < 65 && y >= 3 && y < 25 {
				continue
			}
			char, _, _, _ := screen.GetContent(x, y)
			if char != 'x' {
				t.Fatalf("view drew outside pane at (%d,%d)", x, y)
			}
		}
	}
}

func TestLowCorrectionReducesQRSize(t *testing.T) {
	content := strings.Repeat("x", 250)
	view, err := NewView(content)
	if err != nil {
		t.Fatal(err)
	}
	medium, err := qr.New(content, qr.Medium)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.bitmap) >= len(medium.Bitmap()) {
		t.Fatalf("expected lower correction to reduce QR size, got %d vs %d", len(view.bitmap), len(medium.Bitmap()))
	}
}

func TestNewViewRejectsOversizedContent(t *testing.T) {
	if _, err := NewView(strings.Repeat("x", 10000)); err == nil {
		t.Fatal("expected an error for content too large for a QR code")
	}
}
