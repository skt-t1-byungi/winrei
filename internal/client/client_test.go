package client

import (
	"github.com/skt-t1-byungi/winrei/internal/activity"
	"github.com/skt-t1-byungi/winrei/testdata/phase0"
	"testing"
)

func TestObservationCompatibility(t *testing.T) {
	for name, x := range phase0.Cases() {
		entry := activity.Entry{DeviceID: x.Request.DeviceID, WorkspaceID: x.Request.WorkspaceID, RequestID: x.Request.RequestID, InputID: x.Request.InputID}
		if !valid(x.Want, entry) {
			t.Errorf("rejected %s", name)
		}
	}
}
