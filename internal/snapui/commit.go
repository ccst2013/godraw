package snapui

import (
	"bytes"
	"image/png"

	"github.com/egoist/mygo/transfer"

	"godraw/internal/geo"
	"godraw/internal/snap"
)

// finish copies the region, its shapes and all, to the system's clipboard,
// and closes the capture: Enter, ⌘C, a double click inside the region, or the
// tick's button finish a capture.
func (o *Overlay) finish() {
	if o.editing {
		o.commitText()
	}
	// A shape still being drawn is the user's too: keep it, as letting go
	// of the pointer would.
	if o.Layer.Live() != nil {
		o.Layer.Commit()
		o.bits.Build(o.Layer)
	}
	img := snap.Render(o.Layer, o.region())
	if img == nil {
		o.Toast = "没有可复制的内容"
		return
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		o.Toast = "PNG 编码失败：" + err.Error()
		return
	}
	if !o.hasSvc {
		o.Toast = "剪贴板不可用"
		return
	}
	o.svc.WriteClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, buf.Bytes()))))
	o.close()
}

// region returns what a copy takes: the region chosen, or the whole screen.
func (o *Overlay) region() geo.Box {
	if o.Sel.W >= 1 && o.Sel.H >= 1 {
		return o.Sel
	}
	w, h := o.Shot.DIP()
	return geo.Box{W: w, H: h}
}
