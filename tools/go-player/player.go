package main

// #include "miniaudio.h"
import "C"

import (
	"runtime"

	"github.com/gen2brain/malgo"
	"github.com/joega/yakker/tools/go-player/engine"
)

const sampleRate = engine.Rate
const channels = 2

type player = engine.Player

func startOutput(p *player, null bool) (func(), error) {
	var backends []malgo.Backend
	if null {
		backends = []malgo.Backend{malgo.Backend(C.ma_backend_null)}
	}
	if !null && runtime.GOOS == "linux" {
		backends = []malgo.Backend{malgo.BackendPulseaudio, malgo.BackendAlsa}
	}
	ctx, err := malgo.InitContext(backends, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, err
	}
	closeContext := func() { ctx.Uninit(); ctx.Free() }
	cfg := malgo.DefaultDeviceConfig(malgo.Playback)
	cfg.Playback.Format = malgo.FormatS16
	cfg.Playback.Channels = channels
	cfg.SampleRate = sampleRate
	device, err := malgo.InitDevice(ctx.Context, cfg, malgo.DeviceCallbacks{Data: func(out, in []byte, frames uint32) { p.Render(out) }})
	if err != nil {
		closeContext()
		return nil, err
	}
	closeDevice := func() { device.Uninit(); closeContext() }
	if err = device.Start(); err != nil {
		closeDevice()
		return nil, err
	}
	return closeDevice, nil
}
