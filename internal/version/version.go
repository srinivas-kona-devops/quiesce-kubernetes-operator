// Package version exposes build metadata injected at link time.
package version

import "fmt"

var (
	// Version is the release version, for example v0.1.0.
	Version = "dev"
	// GitCommit is the git SHA the binary was built from.
	GitCommit = "unknown"
	// BuildDate is the RFC 3339 build timestamp.
	BuildDate = "unknown"
)

// String returns a human-readable version string.
func String() string {
	return fmt.Sprintf("%s (commit %s, built %s)", Version, GitCommit, BuildDate)
}
