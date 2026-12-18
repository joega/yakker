//go:build gio && !android

package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"strings"
)

const eglFiles = "__EGL_VENDOR_LIBRARY_FILENAMES"
const vendorDir = "usr/share/glvnd/egl_vendor.d"

// GLVND loads each installed EGL vendor during discovery. On a known
// single-GPU Mesa Wayland system the proprietary NVIDIA compiler can be
// resident even though it cannot render anything. Unknown layouts, offload
// choices and incomplete device views must keep normal vendor discovery.
func singleMesaGPU(root fs.FS) bool {
	entries, err := fs.ReadDir(root, vendorDir)
	if err != nil || len(entries) != 2 || entries[0].Name() != "10_nvidia.json" || entries[1].Name() != "50_mesa.json" {
		return false
	}
	// Manifest names alone are not a guarantee of their contents.
	for _, entry := range entries {
		data, err := fs.ReadFile(root, vendorDir+"/"+entry.Name())
		var manifest struct {
			ICD struct {
				Library string `json:"library_path"`
			}
		}
		expected := "libEGL_mesa.so.0"
		if entry.Name() == "10_nvidia.json" {
			expected = "libEGL_nvidia.so.0"
		}
		if err != nil || json.Unmarshal(data, &manifest) != nil || manifest.ICD.Library != expected {
			return false
		}
	}
	if entries, err = fs.ReadDir(root, "etc/glvnd/egl_vendor.d"); len(entries) != 0 || err != nil && !os.IsNotExist(err) {
		return false
	}
	if _, err = fs.Stat(root, "dev/nvidiactl"); !os.IsNotExist(err) {
		return false
	}
	devices, err := fs.ReadDir(root, "sys/bus/pci/devices")
	if err != nil {
		return false
	}
	var driver string
	for _, dev := range devices {
		path := "sys/bus/pci/devices/" + dev.Name()
		class, err := fs.ReadFile(root, path+"/class")
		if err != nil || len(class) < 8 {
			return false
		}
		if !strings.HasPrefix(string(class), "0x03") {
			continue
		}
		if driver != "" {
			return false
		}
		vendor, err := fs.ReadFile(root, path+"/vendor")
		if err != nil {
			return false
		}
		switch strings.TrimSpace(string(vendor)) {
		case "0x1002":
			driver = "amdgpu"
		case "0x8086":
			driver = "i915"
		default:
			return false
		}
		uevent, err := fs.ReadFile(root, path+"/uevent")
		if err != nil || !strings.Contains("\n"+string(uevent), "\nDRIVER="+driver+"\n") {
			return false
		}
		drm, err := fs.ReadDir(root, path+"/drm")
		if err != nil {
			return false
		}
		found := false
		for _, node := range drm {
			if strings.HasPrefix(node.Name(), "renderD") {
				if _, err := fs.Stat(root, "dev/dri/"+node.Name()); err != nil {
					return false
				}
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return driver != ""
}

func preferMesa(root fs.FS) func() {
	platform := os.Getenv("EGL_PLATFORM")
	if os.Getenv("WAYLAND_DISPLAY") == "" || platform != "" && platform != "wayland" {
		return nil
	}
	for _, key := range []string{"YAKKER_SYSTEM_EGL", eglFiles, "__EGL_VENDOR_LIBRARY_DIRS", "__NV_PRIME_RENDER_OFFLOAD", "__NV_PRIME_RENDER_OFFLOAD_PROVIDER", "__GLX_VENDOR_LIBRARY_NAME", "DRI_PRIME", "MESA_LOADER_DRIVER_OVERRIDE", "GALLIUM_DRIVER", "LIBGL_ALWAYS_SOFTWARE"} {
		if _, ok := os.LookupEnv(key); ok {
			return nil
		}
	}
	if !singleMesaGPU(root) {
		return nil
	}
	if err := os.Setenv(eglFiles, "/"+vendorDir+"/50_mesa.json"); err != nil {
		return nil
	}
	// GLVND initializes once. Do not pass this choice to subsequent helpers.
	return func() { os.Unsetenv(eglFiles) }
}

func init() { prepareGraphics = func() func() { return preferMesa(os.DirFS("/")) } }
