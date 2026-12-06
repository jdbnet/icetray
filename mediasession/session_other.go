//go:build !linux && !windows && !darwin

package mediasession

func Open(Commands)           {}
func Update(Snapshot)         {}
func SetWindowHandle(uintptr) {}
func Close()                  {}
