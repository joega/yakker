package engine

import (
	"bufio"
	"errors"
	"io"
	"net/url"
	"strings"
	"testing"
)

func TestStreamMessage(t *testing.T) {
	for _, header := range []string{"OggS....", "fLaC....", "RIFF....WAVE", "....ftyp"} {
		err := decode(bufio.NewReader(strings.NewReader(header)), nil)
		if !errors.Is(err, errUnsupportedAudio) || !strings.Contains(StreamMessage(err), "MP3") {
			t.Fatalf("%q: %v", header, err)
		}
	}
	u, _ := url.Parse("https://radio.example/secret-token")
	var h playlistCursor
	err := h.hls(t.Context(), u, strings.NewReader("#EXTM3U\n#EXT-X-TARGETDURATION:2\n#EXT-X-KEY:METHOD=AES-128,URI=\"key\"\n#EXTINF:2,\nsegment\n#EXT-X-ENDLIST\n"), io.Discard, 0)
	if !errors.Is(err, errUnsupportedHLS) || !strings.Contains(StreamMessage(err), "HLS") {
		t.Fatal(err)
	}
	if got := StreamMessage(&url.Error{Op: "Get", URL: u.String(), Err: errors.New("secret")}); strings.Contains(got, "secret") {
		t.Fatal(got)
	}
	if got := StreamMessage(httpStatusError(403)); !strings.Contains(got, "403") {
		t.Fatal(got)
	}
}
