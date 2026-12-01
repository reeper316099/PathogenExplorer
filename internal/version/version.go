// Package version holds the app's name and version, used in the About page, exports and the
// HTTP User-Agent. The User-Agent deliberately contains only the project name and version.
package version

// Name and Version identify the build. Version must equal info.version in build/config.yml
// (which feeds the installers' metadata); TestVersionMatchesBuildConfig enforces this, and the
// release workflow checks both against the pushed tag.
var (
	Name    = "PathogenExplorer"
	Version = "0.1.1"
)

// UserAgent is sent on every API request: project name and version only, never personal data.
func UserAgent() string {
	return Name + "/" + Version + " (open-source desktop reference app)"
}
