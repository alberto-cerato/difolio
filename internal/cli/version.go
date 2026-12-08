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

// VersionString returns the formatted version string for `difolio --version`.
// When built via `go install ...@vX.Y.Z` without ldflags, it falls back to Go module build info.
func VersionString() string {
	ver := Version
	if ver == "" || ver == "dev" {
		if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
			ver = bi.Main.Version
		} else {
			ver = "dev"
		}
	}
	if Commit != "" && Date != "" {
		return fmt.Sprintf("difolio %s (%s, %s)", ver, Commit, Date)
	}
	if Commit != "" {
		return fmt.Sprintf("difolio %s (%s)", ver, Commit)
	}
	return fmt.Sprintf("difolio %s", ver)
}
