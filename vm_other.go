//go:build !windows

package main

func newRemote() remote { panic("Windows only") }
