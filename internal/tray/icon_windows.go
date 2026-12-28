//go:build windows

package tray

import _ "embed"

//go:embed icon_windows.ico
var iconBytes []byte
