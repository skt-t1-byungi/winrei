package desktop

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	gdi            = windows.NewLazySystemDLL("gdi32.dll")
	createDC       = gdi.NewProc("CreateCompatibleDC")
	deleteDC       = gdi.NewProc("DeleteDC")
	createDIB      = gdi.NewProc("CreateDIBSection")
	deleteObject   = gdi.NewProc("DeleteObject")
	selectObject   = gdi.NewProc("SelectObject")
	flush          = gdi.NewProc("GdiFlush")
	affinity       = user.NewProc("GetWindowDisplayAffinity")
	printWindow    = user.NewProc("PrintWindow")
	clientRect     = user.NewProc("GetClientRect")
	clientToScreen = user.NewProc("ClientToScreen")

	errProtected = errors.New("capture permissions unavailable or window protected; inspect the app manually")
	errFrame     = errors.New("no usable window image; check that the app is visible and responsive")
	// ErrBlank is a window without content. It may only not have drawn yet.
	ErrBlank   = errors.New("window still empty; wait for the app to draw it")
	renderSlot = make(chan struct{}, 1)
)

// Capture returns a newly rendered PNG of this window only. PrintWindow is
// synchronous and may block in the target. Keep a single outstanding render
// with its own handle, DC and bitmap even if the caller times out.
func Capture(h windows.Handle, w Window) ([]byte, error) {
	select {
	case renderSlot <- struct{}{}:
	default:
		return nil, errors.New("previous capture pending; check that the app is responding")
	}
	var held windows.Handle
	self := windows.CurrentProcess()
	if windows.DuplicateHandle(self, h, self, &held, 0, false, windows.DUPLICATE_SAME_ACCESS) != nil {
		<-renderSlot
		return nil, errStale
	}
	type frame struct {
		data []byte
		err  error
	}
	done := make(chan frame, 1)
	deadline := time.Now().Add(3 * time.Second)
	go func() {
		var f frame
		f.err = withPixels(func() error {
			var err error
			f.data, err = render(held, w, deadline)
			return err
		})
		windows.CloseHandle(held)
		<-renderSlot
		done <- f
	}()
	select {
	case f := <-done:
		return f.data, f.err
	case <-time.After(time.Until(deadline)):
		return nil, errFrame
	}
}

// Check reports whether Capture would accept the window now.
func Check(h windows.Handle, w Window) error {
	return withPixels(func() error {
		_, err := w.capturable(h)
		return err
	})
}

func (w Window) capturable(h windows.Handle) (Window, error) {
	current, err := w.current(h)
	if err != nil {
		return Window{}, err
	}
	if current.Minimized {
		return Window{}, errMinimized
	}
	if !validSize(current.Width, current.Height) {
		return Window{}, errFrame
	}
	var policy uint32
	ok, _, _ := affinity.Call(uintptr(current.Handle), uintptr(unsafe.Pointer(&policy)))
	if ok == 0 || policy != 0 {
		return Window{}, errProtected
	}
	return current, nil
}

// BITMAPINFOHEADER for a top-down, 32-bit BI_RGB DIB.
type bitmapHeader struct {
	size          uint32
	width, height int32
	planes, bits  uint16
	unused        [6]uint32
}

func render(h windows.Handle, w Window, deadline time.Time) ([]byte, error) {
	current, err := w.capturable(h)
	if err != nil {
		return nil, err
	}
	width, height := current.Width, current.Height
	dc, _, _ := createDC.Call(0)
	if dc == 0 {
		return nil, errFrame
	}
	defer deleteDC.Call(dc)
	header := bitmapHeader{size: 40, width: int32(width), height: -int32(height), planes: 1, bits: 32}
	var bits *byte
	dib, _, _ := createDIB.Call(dc, uintptr(unsafe.Pointer(&header)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if dib == 0 {
		return nil, errFrame
	}
	defer deleteObject.Call(dib)
	old, _, _ := selectObject.Call(dc, dib)
	if old == 0 || bits == nil {
		return nil, errFrame
	}
	defer selectObject.Call(dc, old)
	pixels := unsafe.Slice(bits, 4*width*height)
	clear(pixels)
	if err = current.recheck(h); err != nil {
		return nil, err
	}
	if time.Now().After(deadline) {
		return nil, errFrame
	}
	const renderFullContent = 2
	ok, _, _ := printWindow.Call(uintptr(current.Handle), dc, renderFullContent)
	flushed, _, _ := flush.Call()
	if ok == 0 || flushed == 0 {
		return nil, errFrame
	}
	if err = current.recheck(h); err != nil {
		return nil, err
	}
	if !current.hasContent(pixels) {
		return nil, ErrBlank
	}
	for i := 0; i < len(pixels); i += 4 {
		pixels[i], pixels[i+2], pixels[i+3] = pixels[i+2], pixels[i], 255
	}
	img := &image.RGBA{Pix: pixels, Stride: 4 * width, Rect: image.Rect(0, 0, width, height)}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if enc.Encode(&buf, img.SubImage(current.visible())) != nil {
		return nil, errFrame
	}
	if err = current.recheck(h); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// visible is the window without what PrintWindow leaves black on the left, the
// right and the bottom: the invisible border for resizing, and the thin line
// inside it that Windows 11 draws itself.
func (w Window) visible() image.Rectangle {
	whole := image.Rect(0, 0, w.Width, w.Height)
	var r windows.Rect
	if windows.DwmGetWindowAttribute(w.Handle, windows.DWMWA_EXTENDED_FRAME_BOUNDS, unsafe.Pointer(&r), uint32(unsafe.Sizeof(r))) != nil {
		return whole
	}
	seen := image.Rect(int(r.Left), int(r.Top), int(r.Right), int(r.Bottom)).Sub(image.Pt(w.X, w.Y)).Intersect(whole)
	var line uint32
	if seen.Min.X > 0 && windows.DwmGetWindowAttribute(w.Handle, windows.DWMWA_VISIBLE_FRAME_BORDER_THICKNESS, unsafe.Pointer(&line), uint32(unsafe.Sizeof(line))) == nil {
		seen.Min.X, seen.Max.X, seen.Max.Y = seen.Min.X+int(line), seen.Max.X-int(line), seen.Max.Y-int(line)
	}
	if seen.Dx() <= 0 || seen.Dy() <= 0 {
		return whole
	}
	return seen
}

func (w Window) recheck(h windows.Handle) error {
	current, err := w.capturable(h)
	if err != nil {
		return err
	}
	if current != w {
		return errStale
	}
	return nil
}

// A rendered frame around a blank client is insufficient visual evidence.
func (w Window) hasContent(pixels []byte) bool {
	var r windows.Rect
	var origin [2]int32
	hwnd := uintptr(w.Handle)
	ok, _, _ := clientRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	translated, _, _ := clientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&origin)))
	if ok == 0 || translated == 0 {
		return false
	}
	x, y := int(origin[0])-w.X, int(origin[1])-w.Y
	region := image.Rect(x, y, x+int(r.Right), y+int(r.Bottom)).Intersect(image.Rect(0, 0, w.Width, w.Height))
	if region.Empty() {
		return false
	}
	start := (region.Min.Y*w.Width + region.Min.X) * 4
	first := [3]byte(pixels[start:])
	for y := region.Min.Y; y < region.Max.Y; y++ {
		for x := region.Min.X; x < region.Max.X; x++ {
			if [3]byte(pixels[4*(y*w.Width+x):]) != first {
				return true
			}
		}
	}
	return false
}
