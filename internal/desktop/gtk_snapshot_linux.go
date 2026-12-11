//go:build linux

package desktop

import (
	"fmt"
	"image"
	"unsafe"

	"github.com/ebitengine/purego"
)

var gtkSnapshot = func() struct {
	paintableNew         func(uintptr) uintptr
	snapshotNew          func() uintptr
	paintableSnapshot    func(uintptr, uintptr, float64, float64)
	nativeRenderer       func(uintptr) uintptr
	renderTexture        func(uintptr, uintptr, uintptr) uintptr
	widgetWidth          func(uintptr) int32
	widgetHeight         func(uintptr) int32
	windowSetDefaultSize func(uintptr, int32, int32)
	windowIsActive       func(uintptr) bool
	windowGetFocus       func(uintptr) uintptr
	widgetHasFocus       func(uintptr) bool
	textureWidth         func(uintptr) int32
	textureHeight        func(uintptr) int32
	textureDownload      func(uintptr, uintptr, uintptr)
	unref                func(uintptr)
	snapshotFreeToNode   func(uintptr) uintptr
	nodeUnref            func(uintptr)
} {
	var f struct {
		paintableNew         func(uintptr) uintptr
		snapshotNew          func() uintptr
		paintableSnapshot    func(uintptr, uintptr, float64, float64)
		nativeRenderer       func(uintptr) uintptr
		renderTexture        func(uintptr, uintptr, uintptr) uintptr
		widgetWidth          func(uintptr) int32
		widgetHeight         func(uintptr) int32
		windowSetDefaultSize func(uintptr, int32, int32)
		windowIsActive       func(uintptr) bool
		windowGetFocus       func(uintptr) uintptr
		widgetHasFocus       func(uintptr) bool
		textureWidth         func(uintptr) int32
		textureHeight        func(uintptr) int32
		textureDownload      func(uintptr, uintptr, uintptr)
		unref                func(uintptr)
		snapshotFreeToNode   func(uintptr) uintptr
		nodeUnref            func(uintptr)
	}
	gtk, err := purego.Dlopen("libgtk-4.so.1", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	gobject, err := purego.Dlopen("libgobject-2.0.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	purego.RegisterLibFunc(&f.paintableNew, gtk, "gtk_widget_paintable_new")
	purego.RegisterLibFunc(&f.snapshotNew, gtk, "gtk_snapshot_new")
	purego.RegisterLibFunc(&f.paintableSnapshot, gtk, "gdk_paintable_snapshot")
	purego.RegisterLibFunc(&f.nativeRenderer, gtk, "gtk_native_get_renderer")
	purego.RegisterLibFunc(&f.renderTexture, gtk, "gsk_renderer_render_texture")
	purego.RegisterLibFunc(&f.widgetWidth, gtk, "gtk_widget_get_width")
	purego.RegisterLibFunc(&f.widgetHeight, gtk, "gtk_widget_get_height")
	purego.RegisterLibFunc(&f.windowSetDefaultSize, gtk, "gtk_window_set_default_size")
	purego.RegisterLibFunc(&f.windowIsActive, gtk, "gtk_window_is_active")
	purego.RegisterLibFunc(&f.windowGetFocus, gtk, "gtk_window_get_focus")
	purego.RegisterLibFunc(&f.textureWidth, gtk, "gdk_texture_get_width")
	purego.RegisterLibFunc(&f.textureHeight, gtk, "gdk_texture_get_height")
	purego.RegisterLibFunc(&f.textureDownload, gtk, "gdk_texture_download")
	purego.RegisterLibFunc(&f.unref, gobject, "g_object_unref")
	purego.RegisterLibFunc(&f.snapshotFreeToNode, gtk, "gtk_snapshot_free_to_node")
	purego.RegisterLibFunc(&f.nodeUnref, gtk, "gsk_render_node_unref")
	return f
}()

func captureGtkWindow(handle uintptr) (*image.RGBA, error) {
	w, h := gtkSnapshot.widgetWidth(handle), gtkSnapshot.widgetHeight(handle)
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("GTK window has no allocated size: %dx%d", w, h)
	}
	paintable := gtkSnapshot.paintableNew(handle)
	if paintable == 0 {
		return nil, fmt.Errorf("GTK returned no widget paintable")
	}
	defer gtkSnapshot.unref(paintable)
	snapshot := gtkSnapshot.snapshotNew()
	gtkSnapshot.paintableSnapshot(paintable, snapshot, float64(w), float64(h))
	node := gtkSnapshot.snapshotFreeToNode(snapshot)
	if node == 0 {
		return nil, fmt.Errorf("GTK widget paintable produced no render node")
	}
	defer gtkSnapshot.nodeUnref(node)
	renderer := gtkSnapshot.nativeRenderer(handle)
	if renderer == 0 {
		return nil, fmt.Errorf("GTK window has no renderer")
	}
	rect := [4]float32{0, 0, float32(w), float32(h)}
	texture := gtkSnapshot.renderTexture(renderer, node, uintptr(unsafe.Pointer(&rect[0])))
	if texture == 0 {
		return nil, fmt.Errorf("GSK could not render widget snapshot")
	}
	defer gtkSnapshot.unref(texture)
	tw, th := int(gtkSnapshot.textureWidth(texture)), int(gtkSnapshot.textureHeight(texture))
	if tw <= 0 || th <= 0 {
		return nil, fmt.Errorf("invalid GTK snapshot texture: %dx%d", tw, th)
	}
	img := image.NewRGBA(image.Rect(0, 0, tw, th))
	gtkSnapshot.textureDownload(texture, uintptr(unsafe.Pointer(&img.Pix[0])), uintptr(img.Stride))
	return img, nil
}

func gtkWindowResize(handle uintptr, width, height int32) {
	gtkSnapshot.windowSetDefaultSize(handle, width, height)
}

func gtkWindowFocused(handle uintptr) bool {
	return gtkSnapshot.windowIsActive(handle) && gtkSnapshot.windowGetFocus(handle) != 0
}
