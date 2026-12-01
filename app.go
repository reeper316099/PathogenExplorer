package main

import (
	"errors"
	"runtime"
	"sort"

	"github.com/reeper316099/pathogenexplorer/internal/cache"
	"github.com/reeper316099/pathogenexplorer/internal/fetch"
	"github.com/reeper316099/pathogenexplorer/internal/netlayer"
	"github.com/reeper316099/pathogenexplorer/internal/opener"
	"github.com/reeper316099/pathogenexplorer/internal/settings"
	"github.com/reeper316099/pathogenexplorer/internal/version"
)

// AppService is the ONLY Go type bound to the frontend. Every exported method below becomes a
// callable TypeScript function, so the list is kept short and each method validates its input.
//
// Bound in Phase 2 (shell):
//   - AppInfo: name, version, platform and the hosts the app talks to (About page).
//   - NetStatus: offline flag and cache statistics (status bar).
//   - SetOfflineMode: user forces offline mode (serve only cached data).
//   - ClearCache: Help > Clear cache.
//   - OpenExternal: open an allowlisted https link in the system browser.
//   - GetSettings / SetTheme: remember light/dark/system theme.
//
// Planned for later phases (not bound yet): Search, GetProfile, Compare, Browse, GetTree, Export,
// SaveFile. Each will be added here with argument validation when its phase starts.
type AppService struct {
	fetcher  *fetch.Fetcher
	cache    *cache.Cache
	settings *settings.Store
	opener   *opener.Opener
	apiHosts []string
}

// AppInfo is shown on the About page.
type AppInfo struct {
	Name      string   `json:"name"`
	Version   string   `json:"version"`
	GoVersion string   `json:"goVersion"`
	Platform  string   `json:"platform"`
	APIHosts  []string `json:"apiHosts"`
}

// NetStatus feeds the status bar.
type NetStatus struct {
	Offline       bool        `json:"offline"`
	ForcedOffline bool        `json:"forcedOffline"`
	Cache         cache.Stats `json:"cache"`
}

// UISettings is the subset of settings the frontend reads.
type UISettings struct {
	Theme string `json:"theme"`
}

// ErrInvalidArgument is returned when the frontend passes a value Go will not accept.
var ErrInvalidArgument = errors.New("invalid argument")

// newAppService wires the service to its dependencies; the API host list comes from the netlayer
// allowlist so the About page can never drift from what the code actually contacts.
func newAppService(f *fetch.Fetcher, c *cache.Cache, s *settings.Store, o *opener.Opener) *AppService {
	hosts := make([]string, 0, len(netlayer.DefaultPolicies()))
	for h := range netlayer.DefaultPolicies() {
		hosts = append(hosts, h)
	}
	sort.Strings(hosts)
	return &AppService{fetcher: f, cache: c, settings: s, opener: o, apiHosts: hosts}
}

// AppInfo returns static information about this build.
func (a *AppService) AppInfo() AppInfo {
	return AppInfo{Name: version.Name, Version: version.Version, GoVersion: runtime.Version(),
		Platform: runtime.GOOS + "/" + runtime.GOARCH, APIHosts: append([]string(nil), a.apiHosts...)}
}

// NetStatus reports offline state and cache statistics.
func (a *AppService) NetStatus() NetStatus {
	return NetStatus{Offline: a.fetcher.Offline(), ForcedOffline: a.fetcher.ForcedOffline(), Cache: a.cache.Stats()}
}

// SetOfflineMode turns forced offline mode on or off.
func (a *AppService) SetOfflineMode(on bool) {
	a.fetcher.SetOffline(on)
}

// ClearCache deletes all cached API responses.
func (a *AppService) ClearCache() error {
	return a.cache.Clear()
}

// OpenExternal opens url in the system browser if, and only if, it passes the opener allowlist.
func (a *AppService) OpenExternal(url string) error {
	return a.opener.Open(url)
}

// GetSettings returns the UI-relevant settings.
func (a *AppService) GetSettings() UISettings {
	return UISettings{Theme: string(a.settings.Get().Theme)}
}

// SetTheme validates and stores the theme ("system", "light" or "dark").
func (a *AppService) SetTheme(theme string) error {
	switch settings.Theme(theme) {
	case settings.ThemeSystem, settings.ThemeLight, settings.ThemeDark:
		return a.settings.SetTheme(settings.Theme(theme))
	default:
		return ErrInvalidArgument
	}
}
