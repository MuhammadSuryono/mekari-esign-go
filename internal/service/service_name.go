package service

import (
	"fmt"
	"regexp"
)

const (
	// DefaultServiceName is the Windows service name used by the standard installer.
	DefaultServiceName        = "MekariEsign"
	DefaultServiceDisplayName = "Mekari E-Sign Service"
)

var serviceNamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,80}$`)

// ValidateServiceName ensures a Windows service name is safe to embed in the
// service binary path and in scheduled task names.
func ValidateServiceName(name string) error {
	if !serviceNamePattern.MatchString(name) {
		return fmt.Errorf("invalid service name %q: use 1-80 characters of A-Z, a-z, 0-9, '_', '.' or '-'", name)
	}
	return nil
}

// DisplayNameFor returns a human-friendly display name for a service instance.
func DisplayNameFor(name string) string {
	if name == DefaultServiceName {
		return DefaultServiceDisplayName
	}
	return fmt.Sprintf("%s (%s)", DefaultServiceDisplayName, name)
}

// UpdaterTaskNameFor returns a unique scheduled task name per service instance.
func UpdaterTaskNameFor(name string) string {
	if name == DefaultServiceName {
		return "MekariEsignUpdater"
	}
	return "MekariEsignUpdater_" + name
}
