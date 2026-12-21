//go:build e2e

package hostui

import "os"

// The automation plugin cannot click Windows notification icons.
func init() { previewTray = os.Getenv("MYGO_TRAY_PREVIEW") == "1" }
