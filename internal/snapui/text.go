package snapui

import (
	"github.com/egoist/mygo/ui"

	"godraw/internal/geo"
	"godraw/internal/snap"
)

// beginText starts writing text where the pointer went down.
func (o *Overlay) beginText(p geo.Vec) {
	o.editing = true
	o.text = ""
	o.textAt = p
	o.editKey++
}

// textInput builds the field text is written in, where it will show.
func (o *Overlay) textInput(c *ui.Context) {
	if !o.editing {
		return
	}
	size := snap.FontOf(o.Layer.Style.Width)
	field := ui.TextInputBase(c.Key(o.editKey), &o.text).
		Absolute().Left(float32(o.textAt.X)).Top(float32(o.textAt.Y - 2)).
		Width(300).Height(float32(size * 1.5)).
		FontSize(float32(size)).Label("文字").AutoFocus()
	field.Placeholder("输入文字后回车")
	field.OnSubmit(o.commitText)
}

// commitText keeps what was written, as a shape of the layer.
func (o *Overlay) commitText() {
	if !o.editing {
		return
	}
	o.editing = false
	if o.Layer.AddText(o.textAt, o.text) != nil {
		o.bits.Build(o.Layer)
	}
	o.text = ""
	o.wants = true
}

// cancelText drops what was written.
func (o *Overlay) cancelText() {
	o.editing = false
	o.text = ""
	o.wants = true
}
