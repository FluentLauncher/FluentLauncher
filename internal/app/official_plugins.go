package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"fluentlauncher/internal/plugin"
	"fluentlauncher/internal/plugin/protocol"
	"fluentlauncher/internal/store"
	"fluentlauncher/locales"
)

type officialState struct {
	client     *plugin.CatalogClient
	catalog    *plugin.Catalog
	loaded     bool
	busy       bool
	installing bool
	message    string
}

type packageOperation struct {
	key                 string
	id, name, version   string
	phase               packagePhase
	downloaded, total   int64
	previouslyInstalled bool
	cancel              context.CancelFunc
	committing          atomic.Bool
}

type packagePhase uint8

const (
	packageDownloading packagePhase = iota
	packageVerifying
	packageInstalling
	packageSelecting
	packageUninstalling
)

func (phase packagePhase) String() string {
	switch phase {
	case packageVerifying:
		return locales.MarketVerifying()
	case packageInstalling:
		return locales.MarketInstalling()
	case packageSelecting:
		return locales.SettingsDialogPluginPackage()
	case packageUninstalling:
		return locales.MarketUninstalling()
	default:
		return locales.MarketDownloading()
	}
}

func pluginInstalled(installed []protocol.Registration, id string) bool {
	for _, item := range installed {
		if item.Manifest.ID == id {
			return true
		}
	}
	return false
}

const localInstallOpKey = "__local__"

func (a *App) pluginOperation(id string) *packageOperation {
	if id == "" || a.market.operations == nil {
		return nil
	}
	return a.market.operations[id]
}

func (a *App) isPluginBusy(id string) bool {
	return a.pluginOperation(id) != nil
}

func (a *App) hasLocalInstallOp() bool {
	return a.market.operations != nil && a.market.operations[localInstallOpKey] != nil
}

func (a *App) activePluginOperations() []*packageOperation {
	if len(a.market.operationOrder) == 0 {
		return nil
	}
	out := make([]*packageOperation, 0, len(a.market.operationOrder))
	for _, key := range a.market.operationOrder {
		if op := a.market.operations[key]; op != nil {
			out = append(out, op)
		}
	}
	return out
}

func (a *App) syncActiveOperationFields() {
	a.official.installing = len(a.market.operations) > 0
	a.market.operation = nil
	for i := len(a.market.operationOrder) - 1; i >= 0; i-- {
		if op := a.market.operations[a.market.operationOrder[i]]; op != nil {
			a.market.operation = op
			break
		}
	}
}

func (a *App) hasOperation(op *packageOperation) bool {
	if op == nil || a.market.operations == nil {
		return false
	}
	return a.market.operations[op.key] == op
}

func (a *App) rebindOperationKey(op *packageOperation, newID string) bool {
	if op == nil || newID == "" || !a.hasOperation(op) {
		return false
	}
	if existing := a.market.operations[newID]; existing != nil && existing != op {
		return false
	}
	oldKey := op.key
	delete(a.market.operations, oldKey)
	op.key = newID
	op.id = newID
	a.market.operations[newID] = op
	for i, k := range a.market.operationOrder {
		if k == oldKey {
			a.market.operationOrder[i] = newID
			break
		}
	}
	a.syncActiveOperationFields()
	return true
}

func (a *App) beginPluginOperation(id, name, version string) (*packageOperation, context.Context) {
	key := id
	if key == "" {
		key = localInstallOpKey
	}
	if a.market.operations == nil {
		a.market.operations = map[string]*packageOperation{}
	}
	if a.market.operations[key] != nil {
		return nil, nil
	}
	a.flushPluginSettings()
	parent := a.updates.ctx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, 5*time.Minute)
	op := &packageOperation{
		key:                 key,
		id:                  id,
		name:                name,
		version:             version,
		phase:               packageDownloading,
		cancel:              cancel,
		previouslyInstalled: id != "" && pluginInstalled(a.pluginRepo.Installed(), id),
	}
	a.market.operations[key] = op
	a.market.operationOrder = append(a.market.operationOrder, key)
	if id != "" && a.market.opErrors != nil {
		delete(a.market.opErrors, id)
	}
	if a.market.feedbackID == id || id == "" {
		a.market.feedback, a.market.feedbackID, a.market.failed = "", "", false
	}
	a.syncActiveOperationFields()
	return op, ctx
}

func (a *App) finishPluginOperation(op *packageOperation, err error) {
	if !a.hasOperation(op) || a.deferUntilSaved(func() { a.finishPluginOperation(op, err) }) {
		return
	}
	if err != nil {
		a.endPluginOperation(op)

		a.market.failed = !errors.Is(err, context.Canceled)
		if a.market.failed {
			msg := locales.PluginCatalogFailed(err)
			a.market.feedback = msg
			if op.id != "" {
				if a.market.opErrors == nil {
					a.market.opErrors = map[string]string{}
				}
				a.market.opErrors[op.id] = msg
			}
		} else {
			a.market.feedback = locales.MarketCancelled()
		}
		return
	}
	if op.id != "" && a.market.opErrors != nil {
		delete(a.market.opErrors, op.id)
	}
	if !op.previouslyInstalled {
		a.settingsDraft.Plugins.EnabledIDs = toggleID(a.settingsDraft.Plugins.EnabledIDs, op.id, true)
	}
	// Finish includes durable configuration. Keep a disabled plugin disabled
	// across updates and do not claim activation when saving failed.
	if a.config != nil {
		a.saveConfiguration(store.ConfigurationPackage{Settings: a.settingsDraft}, func(err error) { a.finishPluginActivation(op, err) })
		return
	}
	a.finishPluginActivation(op, nil)
}

func (a *App) endPluginOperation(op *packageOperation) {
	op.cancel()
	delete(a.market.operations, op.key)
	nextOrder := a.market.operationOrder[:0]
	for _, k := range a.market.operationOrder {
		if k != op.key {
			nextOrder = append(nextOrder, k)
		}
	}
	a.market.operationOrder = nextOrder
	a.syncActiveOperationFields()
	a.market.feedbackID = op.id
}

func (a *App) finishPluginActivation(op *packageOperation, err error) {
	a.endPluginOperation(op)
	if err != nil {
		a.market.failed = true
		msg := locales.MarketSaveFailed() + " " + err.Error()
		a.market.feedback = msg
		if op.id != "" {
			if a.market.opErrors == nil {
				a.market.opErrors = map[string]string{}
			}
			a.market.opErrors[op.id] = msg
		}
		a.settingsDraft.Plugins.EnabledIDs = toggleID(a.settingsDraft.Plugins.EnabledIDs, op.id, containsFold(a.settings.Plugins.EnabledIDs, op.id))
		a.plugins.Configure(a.pluginRepo.Installed(), a.settingsDraft.Plugins)
		return
	}
	a.plugins.Configure(a.pluginRepo.Installed(), a.settingsDraft.Plugins)
	a.market.failed = false
	a.market.feedback = op.name + " · " + op.version + " · " + locales.MarketInstalledSuccess()
	if op.previouslyInstalled {
		a.market.feedback = op.name + " · " + op.version + " · " + locales.MarketUpdatedSuccess()
	}
	a.settingsError = ""
}

func (a *App) officialPlugins() []plugin.OfficialPlugin {
	if a.official.catalog != nil {
		return a.official.catalog.Localized()
	}
	return plugin.OfficialPlugins() // Display metadata only; no unverified downloads.
}

func (a *App) refreshOfficialCatalog(force bool) {
	if a.official.client == nil || a.official.busy {
		return
	}
	a.official.loaded, a.official.busy = true, true
	a.official.message = locales.PluginCatalogLoading()
	client := a.official.client
	parent := a.updates.ctx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	go func() {
		defer cancel()
		if !client.Configured() {
			a.publishUpdate(func() { a.official.busy = false; a.official.message = locales.PluginCatalogUnconfigured() })
			return
		}
		if !force {
			if cached, err := client.Cached(); err == nil {
				a.publishUpdate(func() { a.official.catalog = cached })
			}
		}
		catalog, err := client.Refresh(ctx)
		a.publishUpdate(func() {
			a.official.busy = false
			if err != nil {
				a.official.message = locales.PluginCatalogFailed(err)
				return
			}
			a.official.catalog = catalog
			a.official.message = locales.PluginCatalogReady()
		})
	}()
}

func (a *App) installOfficialPlugin(entry plugin.OfficialPlugin) {
	if a.isPluginBusy(entry.ID) || a.official.catalog == nil || entry.Version == "" || a.official.client == nil {
		return
	}
	op, ctx := a.beginPluginOperation(entry.ID, entry.Name, entry.Version)
	if op == nil {
		return
	}
	client := a.official.client
	go func() {
		defer op.cancel()
		err := a.downloadAndInstallOfficial(ctx, client, entry, op)
		a.publishUpdate(func() { a.finishPluginOperation(op, err) })
	}()
}

// updateAllOfficialPlugins starts concurrent upgrades for every outdated official
// plugin that is not already being updated and has all required host services.
func (a *App) updateAllOfficialPlugins() {
	if a.official.catalog == nil || a.official.client == nil {
		return
	}
	for _, item := range a.marketItems() {
		if item.UpdateAvailable() && item.Official != nil && !a.isPluginBusy(item.ID) && len(item.MissingServices()) == 0 {
			a.installOfficialPlugin(*item.Official)
		}
	}
}

func (a *App) downloadAndInstallOfficial(ctx context.Context, client *plugin.CatalogClient, entry plugin.OfficialPlugin, op *packageOperation) error {
	cache := filepath.Join(a.dataDir, "cache")
	if err := os.MkdirAll(cache, 0700); err != nil {
		return err
	}
	work, err := os.MkdirTemp(cache, "plugin-install-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	archive := filepath.Join(work, "plugin.zip")
	if err := client.DownloadWithProgress(ctx, entry, archive, func(downloaded, total int64) {
		a.publishUpdate(func() {
			if !a.hasOperation(op) {
				return
			}
			op.downloaded, op.total = downloaded, total
			if downloaded == total {
				op.phase = packageVerifying
			}
		})
	}); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	op.committing.Store(true)
	a.publishUpdate(func() {
		if a.hasOperation(op) {
			op.phase = packageInstalling
		}
	})
	return a.plugins.ReplacePackage(entry.ID, func() ([]protocol.Registration, error) {
		if _, err := a.pluginRepo.Install(archive, true); err != nil {
			return nil, err
		}
		return a.pluginRepo.Installed(), nil
	})
}
