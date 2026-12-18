package qrcode

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	qr "github.com/skip2/go-qrcode"
)

type View struct {
	*tview.Box
	bitmap [][]bool
}

func NewView(content string) (*View, error) {
	code, err := qr.New(content, qr.Low)
	if err != nil {
		return nil, err
	}
	return &View{Box: tview.NewBox(), bitmap: code.Bitmap()}, nil
}

func NewWaitingView() *View {
	return &View{Box: tview.NewBox()}
}

func (v *View) Draw(screen tcell.Screen) {
	v.Box.DrawForSubclass(screen, v)
	x, y, width, height := v.GetInnerRect()
	if width == 0 || height == 0 {
		return
	}

	status := "Link WhatsApp: connecting and waiting for QR code..."
	if v.bitmap != nil {
		status = "Link WhatsApp: scan using Linked devices on your phone"
	}
	tview.Print(screen, status, x, y, width, tview.AlignLeft, tcell.ColorWhite)
	if width < 3 || height < 4 {
		return
	}

	border := tcell.StyleDefault.Foreground(tcell.ColorAqua).Background(v.GetBackgroundColor())
	for col := 0; col < width; col++ {
		screen.SetContent(x+col, y+1, '─', nil, border)
		screen.SetContent(x+col, y+height-1, '─', nil, border)
	}
	for row := 2; row < height-1; row++ {
		screen.SetContent(x, y+row, '│', nil, border)
		screen.SetContent(x+width-1, y+row, '│', nil, border)
	}
	screen.SetContent(x, y+1, '┌', nil, border)
	screen.SetContent(x+width-1, y+1, '┐', nil, border)
	screen.SetContent(x, y+height-1, '└', nil, border)
	screen.SetContent(x+width-1, y+height-1, '┘', nil, border)

	areaX, areaY, areaWidth, areaHeight := x+1, y+2, width-2, height-3
	if v.bitmap == nil {
		tview.Print(screen, "QR code will appear here", areaX, areaY+areaHeight/2, areaWidth, tview.AlignCenter, tcell.ColorWhite)
		return
	}

	size := len(v.bitmap)
	scale := min(areaWidth/size, areaHeight*2/size)
	if scale < 1 {
		tview.Print(screen, "QR code does not fit", areaX, areaY, areaWidth, tview.AlignLeft, tcell.ColorWhite)
		if areaHeight > 1 {
			tview.Print(screen, "Enlarge window or reduce font size", areaX, areaY+1, areaWidth, tview.AlignLeft, tcell.ColorWhite)
		}
		return
	}

	qrWidth := size * scale
	qrHeight := (size*scale + 1) / 2
	startX := areaX + (areaWidth-qrWidth)/2
	startY := areaY + (areaHeight-qrHeight)/2
	for row := 0; row < qrHeight; row++ {
		for col := 0; col < qrWidth; col++ {
			top := v.bitmap[row*2/scale][col/scale]
			bottomRow := row*2 + 1
			bottom := bottomRow < size*scale && v.bitmap[bottomRow/scale][col/scale]
			foreground, background := tcell.ColorWhite, tcell.ColorWhite
			if top {
				foreground = tcell.ColorBlack
			}
			if bottom {
				background = tcell.ColorBlack
			}
			style := tcell.StyleDefault.Foreground(foreground).Background(background)
			screen.SetContent(startX+col, startY+row, '▀', nil, style)
		}
	}
}
