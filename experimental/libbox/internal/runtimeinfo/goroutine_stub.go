//go:build !badlinkname || go1.27

package runtimeinfo

func collectGoroutines() *GoroutineReport {
	return nil
}
