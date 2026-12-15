//go:build windows

// Package apps discovers installed applications and launches entries.
package apps

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"

	"fluentlauncher/internal/core/model"
	"fluentlauncher/internal/core/settings"
	"fluentlauncher/internal/winapi/shortcut"
	"fluentlauncher/locales"
)

// Catalog lists Start menu, desktop and portable applications. Installed
// apps come from the shell; portable folders and PATH are scanned here.
type Catalog struct {
	mu      sync.Mutex
	options settings.CatalogOptions
	warning string
	changed func()
	cancel  context.CancelFunc
}

func NewCatalog(options settings.CatalogOptions) *Catalog {
	return &Catalog{options: options}
}

func (c *Catalog) SetOptions(options settings.CatalogOptions) {
	c.mu.Lock()
	c.options = options
	c.mu.Unlock()
}

func (c *Catalog) Warning() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.warning
}

func (c *Catalog) SetChanged(fn func()) {
	c.mu.Lock()
	c.changed = fn
	c.mu.Unlock()
}

// Discover reads the shell's installed apps and supplements them with
// portable folders and PATH. It must run off the main thread.
func (c *Catalog) Discover(ctx context.Context) ([]model.Entry, error) {
	c.mu.Lock()
	options := c.options
	c.mu.Unlock()

	entries := make([]model.Entry, 0, 256)
	seen := map[string]bool{}
	add := func(entry model.Entry) {
		if entry.ID == "" || seen[entry.ID] {
			return
		}
		seen[entry.ID] = true
		entries = append(entries, entry)
	}

	installed, err := mygo.Shell.InstalledApps()
	if err != nil {
		c.setWarning(locales.LaunchShellAppsWarning(err))
	}
	installedNames := make(map[string]bool, len(installed))
	for _, app := range installed {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if app.Name == "" || app.Path == "" {
			continue
		}
		if !options.IncludeStoreApps && isStoreApp(app.ID) {
			continue
		}
		installedNames[strings.ToLower(app.Name)] = true
		add(model.Entry{
			ID:           appID(app.Path, ""),
			Title:        app.Name,
			Subtitle:     appSubtitle(app.Path),
			LaunchTarget: app.Path,
			Aliases:      appIDAliases(app.ID, app.Name),
			Kind:         model.Application,
			SourceID:     "applications",
			IconPath:     app.Path,
			AppID:        app.ID,
		})
	}

	// The Applications folder only lists the Start menu, so shortcuts that
	// live solely on the desktop (Toolbox or unzipped IDEs) are scanned here.
	// Their IDs come from the shortcut target, not shell:AppsFolder, so a
	// shortcut that the Start menu also has is recognized by its name.
	for _, root := range desktopRoots() {
		scanRoot(ctx, root, false, installedNames, add)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	roots := make([]string, 0)
	roots = append(roots, options.PortableDirectories...)
	for _, root := range roots {
		if root == "" {
			continue
		}
		scanRoot(ctx, root, true, nil, add)
	}
	if options.IncludePath {
		seenPath := make(map[string]bool)
		for _, root := range filepath.SplitList(os.Getenv("PATH")) {
			root = strings.Trim(root, "\" ")
			if root == "" {
				continue
			}
			key := strings.ToLower(filepath.Clean(root))
			if seenPath[key] {
				continue
			}
			seenPath[key] = true
			scanRoot(ctx, root, false, nil, add)
		}
	}
	sort.SliceStable(entries, func(i, j int) bool {
		return strings.ToLower(entries[i].Title) < strings.ToLower(entries[j].Title)
	})
	return entries, nil
}

func (c *Catalog) setWarning(message string) {
	c.mu.Lock()
	c.warning = message
	c.mu.Unlock()
}

func scanRoot(ctx context.Context, root string, recursive bool, skipNames map[string]bool, add func(model.Entry)) {
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return
	}
	walk := func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if d.IsDir() {
			if path != root && !recursive {
				return filepath.SkipDir
			}
			if d.Type()&(os.ModeSymlink|os.ModeIrregular) != 0 {
				return filepath.SkipDir
			}
			return nil
		}
		if !launchable(path) {
			return nil
		}
		base := filepath.Base(path)
		ext := filepath.Ext(base)
		title := strings.TrimSuffix(base, ext)
		if skipNames != nil && skipNames[strings.ToLower(title)] {
			return nil
		}
		identity, arguments := path, ""
		var aliases []string
		if strings.EqualFold(ext, ".lnk") {
			if target, ok := shortcut.Resolve(path); ok {
				identity, arguments = target.Path, target.Arguments
				name := strings.TrimSuffix(filepath.Base(target.Path), filepath.Ext(target.Path))
				if name != "" {
					aliases = []string{name}
				}
			}
		}
		add(model.Entry{
			ID:           appID(identity, arguments),
			Title:        title,
			Subtitle:     path,
			LaunchTarget: path,
			Aliases:      aliases,
			Kind:         model.Application,
			SourceID:     "applications",
			IconPath:     path,
		})
		return nil
	}
	_ = filepath.WalkDir(root, walk)
}

// desktopRoots returns the user's and the public desktop. Known folders
// follow redirection (OneDrive, another drive), which %USERPROFILE%\Desktop
// does not.
func desktopRoots() []string {
	roots := make([]string, 0, 2)
	for _, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Desktop, windows.FOLDERID_PublicDesktop} {
		if path, err := windows.KnownFolderPath(id, windows.KF_FLAG_DEFAULT); err == nil && path != "" {
			roots = append(roots, path)
		}
	}
	return roots
}

func launchable(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".lnk", ".appref-ms", ".exe":
		return true
	}
	return false
}

// appSubtitle shows a readable origin for an entry: packaged apps carry
// a shell:AppsFolder identifier, which reads as noise in a result row.
func appSubtitle(path string) string {
	const prefix = "shell:AppsFolder\\"
	if !strings.HasPrefix(path, prefix) {
		return path
	}
	name := strings.Split(strings.TrimPrefix(path, prefix), "!")[0]
	if i := strings.LastIndex(name, "_"); i > 0 {
		name = name[:i]
	}
	return locales.LaunchPackagedAppSubtitle(name)
}

// appIDAliases derives an English search name from an AppUserModelID, so a
// localized title such as "文件资源管理器" is still found by "explorer":
//
//	Microsoft.Windows.Explorer                    → Explorer
//	Microsoft.WindowsCalculator_8wekyb3d8bbwe!App → WindowsCalculator, Calculator
//	{1AC14E77-…}\cmd.exe                          → cmd
//
// Generated IDs ({GUID}) and names equal to the title add nothing.
func appIDAliases(id, title string) []string {
	var name string
	if i := strings.LastIndexAny(id, `\/`); i >= 0 {
		file := id[i+1:]
		switch strings.ToLower(filepath.Ext(file)) {
		case ".exe", ".msc", ".cpl", ".com", ".bat", ".cmd":
			name = strings.TrimSuffix(file, filepath.Ext(file))
		}
	} else {
		pkg := strings.Split(id, "!")[0]
		if i := strings.LastIndex(pkg, "_"); i > 0 {
			pkg = pkg[:i]
		}
		name = pkg[strings.LastIndex(pkg, ".")+1:]
	}
	if name == "" || strings.ContainsAny(name, "{}") || strings.EqualFold(name, title) {
		return nil
	}
	aliases := []string{name}
	if rest, ok := strings.CutPrefix(name, "Windows"); ok && len(rest) >= 3 {
		aliases = append(aliases, rest)
	}
	return aliases
}

func appID(identity, arguments string) string {
	sum := sha256.Sum256([]byte(strings.ToUpper(identity) + "\x00" + arguments))
	return "app:" + hex.EncodeToString(sum[:])
}

func (c *Catalog) Close() {
	c.mu.Lock()
	cancel := c.cancel
	c.cancel = nil
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func isStoreApp(appID string) bool {
	return appID != "" && !strings.ContainsAny(appID, `\/`) && strings.Contains(appID, "!")
}

func startMenuRoots() []string {
	var roots []string
	for _, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Programs, windows.FOLDERID_CommonPrograms} {
		if path, err := windows.KnownFolderPath(id, windows.KF_FLAG_DEFAULT); err == nil && path != "" {
			roots = append(roots, path)
		}
	}
	if len(roots) > 0 {
		return roots
	}
	return []string{
		filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs"),
		filepath.Join(os.Getenv("ProgramData"), "Microsoft", "Windows", "Start Menu", "Programs"),
	}
}

// Watch starts coarse hints-only watches on the application roots. A change
// means "rediscover", not which file changed; the app debounces it.
func (c *Catalog) Watch(ctx context.Context) {
	c.mu.Lock()
	if c.cancel != nil {
		c.mu.Unlock()
		return
	}
	watchCtx, cancel := context.WithCancel(ctx)
	c.cancel = cancel
	options := c.options
	c.mu.Unlock()

	var roots []struct {
		path      string
		recursive bool
	}
	for _, root := range startMenuRoots() {
		roots = append(roots, struct {
			path      string
			recursive bool
		}{root, true})
	}
	for _, root := range desktopRoots() {
		roots = append(roots, struct {
			path      string
			recursive bool
		}{root, false})
	}
	for _, root := range options.PortableDirectories {
		roots = append(roots, struct {
			path      string
			recursive bool
		}{root, true})
	}
	for _, root := range roots {
		if root.path == "" {
			continue
		}
		go c.watchRoot(watchCtx, root.path, root.recursive)
	}
}

func (c *Catalog) watchRoot(ctx context.Context, root string, recursive bool) {
	watcher, err := mygo.WatchFiles(ctx, root, mygo.FileWatchOptions{
		Recursive: recursive,
		HintsOnly: true,
	})
	if err != nil {
		c.setWarning(locales.LaunchWatchRootFailed(root, err))
		return
	}
	defer watcher.Close()
	for {
		events, err := watcher.Next(ctx)
		if err != nil || len(events) == 0 {
			return
		}
		c.mu.Lock()
		changed := c.changed
		c.mu.Unlock()
		if changed != nil {
			changed()
		}
	}
}
