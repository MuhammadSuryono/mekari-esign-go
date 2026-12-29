//go:build !windows
// +build !windows

package service

// Stub implementations for non-Windows platforms

// RunService is a no-op on non-Windows platforms
func RunService(isDebug bool, app *Application, name string) {
	// On non-Windows, just run the app normally
	app.Run()
}

// InstallService is a no-op on non-Windows platforms
func InstallService(exePath, name string) error {
	return ValidateServiceName(name)
}

// UninstallService is a no-op on non-Windows platforms
func UninstallService(name string) error {
	return ValidateServiceName(name)
}

// StartService is a no-op on non-Windows platforms
func StartService(name string) error {
	return ValidateServiceName(name)
}

// StopService is a no-op on non-Windows platforms
func StopService(name string) error {
	return ValidateServiceName(name)
}

// IsWindowsService always returns false on non-Windows platforms
func IsWindowsService() (bool, error) {
	return false, nil
}
