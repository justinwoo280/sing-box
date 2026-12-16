//go:build badlinkname && go1.27

package oomkiller

// Go 1.27 changed the internal encoding/json cache symbols. Keep the
// optional cache cleanup hook a no-op until a supported linkname is available.
func badCleanup() {}
