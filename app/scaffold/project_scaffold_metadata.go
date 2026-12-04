package scaffold

import (
	"log/slog"

	"github.com/hashicorp/go-version"
)

type Metadata struct {
	MinimumVersion string `yaml:"minimum_version"`
}

// IsCompatible reports whether current meets the scaffold's minimum version.
// A nil logger discards the logs.
func (m Metadata) IsCompatible(l *slog.Logger, current string) (bool, error) {
	if l == nil {
		l = discardLogger
	}

	if m.MinimumVersion == "" || m.MinimumVersion == "*" {
		return true, nil
	}

	if current == "dev" {
		l.Debug("current version is dev, skipping version check")
		return true, nil
	}

	currentVersion, err := version.NewVersion(current)
	if err != nil {
		l.Error("failed to parse current version", "error", err)
		return false, err
	}

	minimumVersion, err := version.NewVersion(m.MinimumVersion)
	if err != nil {
		l.Error("failed to parse minimum version", "error", err)
		return false, err
	}

	return currentVersion.GreaterThanOrEqual(minimumVersion), nil
}
