//go:build gio && !android

package main

import (
	"testing"
	"testing/fstest"
)

func TestMesaSelection(t *testing.T) {
	const gpu = "sys/bus/pci/devices/0000:04:00.0"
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
			root := fstest.MapFS{
				vendorDir + "/10_nvidia.json": {Data: []byte(`{"ICD":{"library_path":"libEGL_nvidia.so.0"}}`)},
				vendorDir + "/50_mesa.json":   {Data: []byte(`{"ICD":{"library_path":"libEGL_mesa.so.0"}}`)},
				gpu + "/class":                {Data: []byte("0x030000\n")}, gpu + "/vendor": {Data: []byte("0x1002\n")},
				gpu + "/uevent":         {Data: []byte("DRIVER=amdgpu\n")},
				gpu + "/drm/renderD128": {}, "dev/dri/renderD128": {},
			}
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
