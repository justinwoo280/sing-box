//go:build !badlinkname || go1.27

package runtimeinfo

func collectBufferPools() []PoolReport {
	return nil
}
