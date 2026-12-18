//go:build gio && !android

package main

import (
	"os"
	"testing"
	"testing/fstest"
)

const gpu = "sys/bus/pci/devices/0000:04:00.0"

func mesaFixture() fstest.MapFS {
	return fstest.MapFS{
		vendorDir + "/10_nvidia.json": {Data: []byte(`{"ICD":{"library_path":"libEGL_nvidia.so.0"}}`)},
		vendorDir + "/50_mesa.json":   {Data: []byte(`{"ICD":{"library_path":"libEGL_mesa.so.0"}}`)},
		gpu + "/class":                {Data: []byte("0x030000\n")}, gpu + "/vendor": {Data: []byte("0x1002\n")},
		gpu + "/uevent":         {Data: []byte("DRIVER=amdgpu\n")},
		gpu + "/drm/renderD128": {}, "dev/dri/renderD128": {},
	}

}
func TestMesaSelection(t *testing.T) {
	for _, tc := range []struct {
		name, path, value string
		want              bool
	}{
		{"amd", "", "", true},
		{"hybrid", "sys/bus/pci/devices/0000:05:00.0/class", "0x030200", false},
		{"nvidia", gpu + "/vendor", "0x10de", false},
		{"driver unknown", gpu + "/uevent", "DRIVER=vfio-pci\n", false},
		{"nonstandard manifest", vendorDir + "/50_mesa.json", "{}", false},
		{"other vendor", vendorDir + "/90_custom.json", "", false},
		{"local override", "etc/glvnd/egl_vendor.d/99_local.json", "", false},
		{"unreadable PCI", "sys/bus/pci/devices/missing/class", "", false},
		{"device passthrough", "dev/nvidiactl", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := mesaFixture()
			if tc.path != "" {
				root[tc.path] = &fstest.MapFile{Data: []byte(tc.value)}
			}
			if got := singleMesaGPU(root); got != tc.want {
				t.Fatal(got)
			}
			delete(root, "dev/dri/renderD128")
			if singleMesaGPU(root) {
				t.Fatal("missing render node")
			}
		})
	}
}

func TestGraphicsOverrides(t *testing.T) {
	// Isolate inherited driver settings in the test process.
	for _, key := range []string{"YAKKER_SYSTEM_EGL", eglFiles, "__EGL_VENDOR_LIBRARY_DIRS", "__NV_PRIME_RENDER_OFFLOAD", "__NV_PRIME_RENDER_OFFLOAD_PROVIDER", "__GLX_VENDOR_LIBRARY_NAME", "DRI_PRIME", "MESA_LOADER_DRIVER_OVERRIDE", "GALLIUM_DRIVER", "LIBGL_ALWAYS_SOFTWARE"} {
		t.Setenv(key, "")
		os.Unsetenv(key)
	}
	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
	t.Setenv("EGL_PLATFORM", "wayland")
	root := mesaFixture()
	undo := preferMesa(root)
	if undo == nil || os.Getenv(eglFiles) != "/"+vendorDir+"/50_mesa.json" {
		t.Fatal("expected Mesa")
	}
	undo()
	if _, ok := os.LookupEnv(eglFiles); ok {
		t.Fatal("environment leaked")
	}
	for _, k := range []string{"YAKKER_SYSTEM_EGL", eglFiles, "__EGL_VENDOR_LIBRARY_DIRS", "DRI_PRIME", "__NV_PRIME_RENDER_OFFLOAD", "EGL_PLATFORM", "LIBGL_ALWAYS_SOFTWARE"} {
		t.Run(k, func(t *testing.T) {
			t.Setenv(k, "override")
			if preferMesa(root) != nil || os.Getenv(k) != "override" {
				t.Fatal("ignored override")
			}
		})
	}
	t.Setenv("WAYLAND_DISPLAY", "")
	if preferMesa(root) != nil {
		t.Fatal("changed X11 discovery")
	}
}
