package tool

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/joega/yakker/internal/recording"
)

func lockRecorderConfiguration(background recording.Background) (*os.File, int, error) {
	lock, err := background.LockConfiguration()
	if err != nil {
		return nil, 0, errors.New("could not lock recording settings; finish switching recording modes or check Storage")
	}
	protocol, err := background.Protocol()
	if err != nil {
		_ = lock.Close()
		return nil, 0, errors.New("could not read background recording settings; check Storage")
	}
	return lock, protocol, nil
}

func compatibleRecorder(bundle string, required int) error {
	if required == 0 {
		return nil
	}
	raw, err := readRegular(filepath.Join(bundle, "recording-protocol.json"), 4096)
	var capability struct{ Protocol int }
	if err != nil || json.Unmarshal(raw, &capability) != nil || capability.Protocol != required {
		return errors.New("this Yakker version cannot use the enabled background recorder. Disable background recording in Storage before installing or restoring it")
	}
	return nil
}
