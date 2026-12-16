package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/joega/yakker/tools/go-player/engine"
)

func TestExportNeverOverwrites(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "my clip.opus")
	p, err := engine.New(1)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	p.Append(make([]int16, sampleRate*channels))
	p.Render(make([]byte, sampleRate*4))
	if err := command(p, "clip 1 "+dest); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(before, []byte("OggS")) || !bytes.Contains(before, []byte("OpusHead")) {
		t.Fatal("invalid clip header")
	}
	if err = command(p, "clip 1 "+dest); err == nil {
		t.Fatal("overwrote a clip")
	}
	after, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("original clip changed")
	}
}
