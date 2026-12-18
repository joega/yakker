package main

import (
	"github.com/gen2brain/malgo"
	"github.com/joega/yakker/tools/go-player/engine"
)

const sampleRate = engine.Rate
const channels = 2

type player = engine.Player

func openOutput(null bool, callbacks malgo.DeviceCallbacks) (func(), error) {
	ctx, err := malgo.InitContext(outputBackends(null), malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, err
	}
	closeContext := func() { ctx.Uninit(); ctx.Free() }
	cfg := malgo.DefaultDeviceConfig(malgo.Playback)
	cfg.Playback.Format = malgo.FormatS16
	cfg.Playback.Channels = channels
	cfg.SampleRate = sampleRate
	device, err := malgo.InitDevice(ctx.Context, cfg, callbacks)
	if err != nil {
		closeContext()
		return nil, err
	}
	closeDevice := func() {
		// Stop wakes the Pulse main loop. Uninit alone can block forever
		// joining its worker after the server vanishes.
		_ = device.Stop()
		device.Uninit()
		closeContext()
	}
	if err = device.Start(); err != nil {
		closeDevice()
		return nil, err
	}
	return closeDevice, nil
}
