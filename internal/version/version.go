// Package version holds the app's name and version, used in the About page, exports and the
// HTTP User-Agent. The User-Agent deliberately contains only the project name and version.
package version

// Name and Version identify the build. Version is overridden at release time with
// -ldflags "-X github.com/reeper316099/pathogenexplorer/internal/version.Version=v0.1.0".
var (
	Name    = "PathogenExplorer"
	Version = "0.1.0-dev"
)

// UserAgent is sent on every API request: project name and version only, never personal data.
func UserAgent() string {
	return Name + "/" + Version + " (open-source desktop reference app)"
}
