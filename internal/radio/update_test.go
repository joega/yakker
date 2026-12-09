package radio

import (
	"context"
	"testing"
	"time"
)

func TestUpdateLeaseRejectsNewPlaybackIntent(t *testing.T) {
	r := &controller{updateUntil: time.Now().Add(time.Minute)}
	for _, action := range []string{"play", "playRecording", "startRecording", "upsertSchedule", "configure"} {
		if _, err := r.command(context.Background(), []byte(`{"action":"`+action+`"}`)); err == nil {
			t.Fatal("accepted during update", action)
		}
	}
	if _, err := r.command(context.Background(), []byte(`{"action":"cancelUpdate"}`)); err != nil || !r.updateUntil.IsZero() {
		t.Fatal("cancel did not release lease", err)
	}
	r.state.Wanted = true
	if _, err := r.command(context.Background(), []byte(`{"action":"prepareUpdate"}`)); err != nil || r.state.UpdateError == "" || !r.updateUntil.IsZero() {
		t.Fatal("reserved while playing", err)
	}
}
