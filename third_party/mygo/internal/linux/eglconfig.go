//go:build linux && !android && (amd64 || arm64)

package linux

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// GTK 3.24 omits EGL_RENDERABLE_TYPE when choosing a Wayland config.
// EGL then defaults to OpenGL ES 1, which recent Mesa builds no longer
// advertise. Retry that empty selection with the API GTK actually bound.
// Only this process's libepoxy dispatch slot changes, not a system file.
var eglConfigCompat struct {
	once sync.Once
	ok   bool
}

func enableEGLConfigCompat() bool {
	eglConfigCompat.once.Do(func() {
		epoxy, err := purego.Dlopen("libepoxy.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		slot, err := purego.Dlsym(epoxy, "epoxy_eglChooseConfig")
		if err != nil {
			return
		}
		egl, err := purego.Dlopen("libEGL.so.1", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		var choose func(display ptr, attrs *int32, configs ptr, size int32, count *int32) uint32
		var queryAPI func() uint32
		if !bind(egl, &choose, "eglChooseConfig") || !bind(egl, &queryAPI, "eglQueryAPI") {
			return
		}
		callback := purego.NewCallback(func(display ptr, attrs *int32, configs ptr, size int32, count *int32) uint32 {
			ok := choose(display, attrs, configs, size, count)
			if ok == 0 || count == nil || *count != 0 || attrs == nil {
				return ok
			}
			var fixed [128]int32
			for i := 0; i < len(fixed)-3; i += 2 {
				key := *(*int32)(unsafe.Add(unsafe.Pointer(attrs), i*4))
				switch key {
				case 0x3040: // EGL_RENDERABLE_TYPE: respect an explicit API.
					return ok
				case 0x3038: // EGL_NONE
					api := int32(4)           // EGL_OPENGL_ES2_BIT
					if queryAPI() == 0x30a2 { // EGL_OPENGL_API
						api = 8 // EGL_OPENGL_BIT
					}
					fixed[i], fixed[i+1], fixed[i+2] = 0x3040, api, 0x3038
					return choose(display, &fixed[0], configs, size, count)
				}
				fixed[i] = key
				fixed[i+1] = *(*int32)(unsafe.Add(unsafe.Pointer(attrs), (i+1)*4))
			}
			return ok
		})
		*(*ptr)(unsafe.Pointer(slot)) = callback
		eglConfigCompat.ok = true
	})
	return eglConfigCompat.ok
}
