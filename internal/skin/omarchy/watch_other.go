//go:build !linux

package omarchy

func readHyprActiveOpacity() float32 { return 1 }

func startWatcher(func()) func() { return func() {} }
