//go:build !linux && !windows && !darwin

package daemon

func openSkyInput(skyDisplay) skyInput { return nil }
