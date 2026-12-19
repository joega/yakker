//go:build gio && !yakker_portable

package main

import (
	"bytes"
	"os"
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestWaveformArtwork(t *testing.T) {
	img := waveformPixels(128)
	if img == nil || img.NRGBAAt(4, 4).A != 0 {
		t.Fatal("missing artwork or unrounded corner")
	}
	// Six mint bars separated by a dark background. Assert byte order
	// independently for the notification image and StatusNotifierItem.
	tray := trayIcon()
	if len(tray) != 1 || len(tray[0].ARGB) != 64*64*4 {
		t.Fatal("missing tray image")
	}
	for x := 24; x <= 104; x += 16 {
		pixel := img.PixOffset(x, 64)
		if !bytes.Equal(img.Pix[pixel:pixel+4], []byte{124, 228, 197, 255}) || img.NRGBAAt(x+8, 64).R != 16 {
			t.Fatalf("wrong waveform at %d", x)
		}
		i := (32*64 + x/2) * 4
		if !bytes.Equal(tray[0].ARGB[i:i+4], []byte{255, 124, 228, 197}) {
			t.Fatal("tray color order")
		}
	}
}

// Exercise the actual freedesktop wire protocol without a launcher or display.
func TestLinuxNoticeWire(t *testing.T) {
	if os.Getenv("YAKKER_TEST_BUS") != "1" {
		t.Skip("needs isolated bus")
	}
	host, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	const service = "org.freedesktop.Notifications"
	received := make(chan map[string]dbus.Variant, 1)
	notify := func(raw dbus.Message, app string, id uint32, icon, title, body string, actions []string, hints map[string]dbus.Variant, timeout int32) (uint32, *dbus.Error) {
		if app != "Yakker" || id != 0 || icon != desktopID || title != "Recording saved" || body != "Music &amp; &lt;News&gt;" || len(actions) != 0 || timeout != -1 {
			t.Errorf("unexpected notice %q %q %q %q", app, icon, title, body)
		}
		// Inspect the original variant. godbus Store re-wraps decoded tuples as av.
		received <- raw.Body[6].(map[string]dbus.Variant)
		return 1, nil
	}
	if err := host.ExportMethodTable(map[string]any{"Notify": notify}, "/org/freedesktop/Notifications", service); err != nil {
		t.Fatal(err)
	}
	if reply, err := host.RequestName(service, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatal(reply, err)
	}
	client, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if err := sendRecordingNotice(t.Context(), client, notice{"Recording saved", "Music & <News>"}, notificationHints()); err != nil {
		t.Fatal(err)
	}
	h := <-received
	data := h["image-data"]
	if h["desktop-entry"].Value() != desktopID || data.Signature().String() != "(iiibiiay)" {
		t.Fatal("wrong notification identity or image signature", data.Signature())
	}
	var img notificationImage
	if err := data.Store(&img); err != nil {
		t.Fatal(err)
	}
	if img.Width != 128 || img.Height != 128 || img.RowStride != 512 || !img.Alpha || img.Bits != 8 || img.Channels != 4 || !bytes.Equal(img.RGBA, waveformPixels(128).Pix) {
		t.Fatal("invalid raw RGBA payload")
	}
}
