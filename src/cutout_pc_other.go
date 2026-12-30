//go:build !windows

package main

func cutoutFreeDisk(string) (int64, bool) { return 0, false }
func cutoutMemory() uint64                { return 0 }
