//go:build !linux || race

package tsxbuild

func limitAddressSpace(uint64) {}
