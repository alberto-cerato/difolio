package cli

import (
	"fmt"
	"runtime/debug"
)

// Build metadata injected at release build time via -ldflags.
var (
	Version = "dev"
	Commit  = ""
	Date    = ""
)

// ResolvedVersion returns the effective semantic version (e.g. "v0.1.0" or "dev"),
// falling back to Go module build info when built via `go install ...@vX.Y.Z`.
func ResolvedVersion() string {
	ver := Version
	if ver == "" || ver == "dev" {
		if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
			ver = bi.Main.Version
		} else {
			ver = "dev"
		}
	}
	return ver
}

// VersionString returns the formatted version string for `difolio --version`.
func VersionString() string {
	ver := ResolvedVersion()
	if Commit != "" && Date != "" {
		return fmt.Sprintf("difolio %s (%s, %s)", ver, Commit, Date)
	}
	if Commit != "" {
		return fmt.Sprintf("difolio %s (%s)", ver, Commit)
	}
	return fmt.Sprintf("difolio %s", ver)
}
