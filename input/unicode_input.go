package input

import (
	"unicode/utf16"

	"github.com/gdamore/tcell/v2"
)

type UnicodeKeyDecoder struct {
	high rune
}

func (d *UnicodeKeyDecoder) Decode(event *tcell.EventKey) (*tcell.EventKey, bool) {
	if event.Key() == tcell.KeyRune {
		r := event.Rune()
		if r >= 0xD800 && r <= 0xDBFF {
			invalid := d.high != 0
			d.high = r
			return nil, invalid
		}
		if r >= 0xDC00 && r <= 0xDFFF {
			if d.high == 0 {
				return nil, true
			}
			combined := utf16.DecodeRune(d.high, r)
			d.high = 0
			return tcell.NewEventKey(tcell.KeyRune, combined, event.Modifiers()), false
		}
	}
	invalid := d.high != 0
	d.high = 0
	return event, invalid
}
