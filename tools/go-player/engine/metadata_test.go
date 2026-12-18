package engine

import (
	"bytes"
	"io"
	"testing"
)

func TestRadioTitlesPreserveAudio(t *testing.T) {
	data := bytes.NewBufferString("abcd")
	data.WriteByte(2)
	block := make([]byte, 32)
	copy(block, "StreamTitle='News  at  noon';")
	data.Write(block)
	data.WriteString("efgh\x00ijkl")
	var title string
	r := &icyReader{r: data, interval: 4, left: 4, title: func(v string) { title = v }}
	got, err := io.ReadAll(r)
	if err != nil || string(got) != "abcdefghijkl" || title != "News at noon" {
		t.Fatal(string(got), title, err)
	}
}
