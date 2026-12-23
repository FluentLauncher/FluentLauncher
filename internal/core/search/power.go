package search

import (
	"context"
	"sort"
	"strings"
	"unicode"

	"fluentlauncher/internal/core/model"
	"fluentlauncher/internal/core/phonetic"
	"fluentlauncher/locales"
)

// Built-in system power and quick system command IDs.
const (
	PowerLockID          = "power:lock"
	PowerSleepID         = "power:sleep"
	PowerHibernateID     = "power:hibernate"
	PowerRestartID       = "power:restart"
	PowerShutdownID      = "power:shutdown"
	PowerSignOutID       = "power:signout"
	PowerScreenOffID     = "power:screenoff"
	SysEmptyRecycleBinID = "sys:empty-recycle-bin"
	SysOpenRecycleBinID  = "sys:open-recycle-bin"
	SysToggleMuteID      = "sys:toggle-mute"
	SysToggleThemeID     = "sys:toggle-theme"
	SysFlushDNSID        = "sys:flush-dns"
)

type systemCommandDef struct {
	ID        string
	Title     func() string
	Desc      func() string
	Category  func() string
	Dangerous bool
	Keywords  []string
	readings  []commandReading
}

var systemCommandCatalog = indexSystemCommands([]systemCommandDef{
	// System power commands
	{
		ID:       PowerLockID,
		Title:    locales.PowerLockTitle,
		Desc:     locales.PowerLockDesc,
		Category: locales.PowerCategory,
		Keywords: []string{"锁屏", "锁定", "锁定屏幕", "鎖定螢幕", "鎖屏", "suoping", "sp", "lock", "lock screen"},
	},
	{
		ID:       PowerSleepID,
		Title:    locales.PowerSleepTitle,
		Desc:     locales.PowerSleepDesc,
		Category: locales.PowerCategory,
		Keywords: []string{"睡眠", "待机", "待機", "shuimian", "sm", "sleep", "suspend", "standby"},
	},
	{
		ID:       PowerHibernateID,
		Title:    locales.PowerHibernateTitle,
		Desc:     locales.PowerHibernateDesc,
		Category: locales.PowerCategory,
		Keywords: []string{"休眠", "xiumian", "xm", "hibernate"},
	},
	{
		ID:        PowerRestartID,
		Title:     locales.PowerRestartTitle,
		Desc:      locales.PowerRestartDesc,
		Category:  locales.PowerCategory,
		Dangerous: true,
		Keywords:  []string{"重启", "重启电脑", "重新启动", "重新啟動", "重啟", "chongqi", "cq", "restart", "reboot"},
	},
	{
		ID:        PowerShutdownID,
		Title:     locales.PowerShutdownTitle,
		Desc:      locales.PowerShutdownDesc,
		Category:  locales.PowerCategory,
		Dangerous: true,
		Keywords:  []string{"关机", "关闭电脑", "關機", "guanji", "gj", "shutdown", "shut down", "poweroff", "power off"},
	},
	{
		ID:        PowerSignOutID,
		Title:     locales.PowerSignOutTitle,
		Desc:      locales.PowerSignOutDesc,
		Category:  locales.PowerCategory,
		Dangerous: true,
		Keywords:  []string{"注销", "注销用户", "登出", "zhuxiao", "zx", "signout", "sign out", "logoff", "logout"},
	},
	{
		ID:       PowerScreenOffID,
		Title:    locales.PowerScreenOffTitle,
		Desc:     locales.PowerScreenOffDesc,
		Category: locales.PowerCategory,
		Keywords: []string{"息屏", "熄屏", "关闭显示器", "關閉顯示器", "关闭屏幕", "xiping", "xp", "screenoff", "screen off", "display off", "turn off display"},
	},

	// Quick system commands
	{
		ID:        SysEmptyRecycleBinID,
		Title:     locales.SysEmptyRecycleTitle,
		Desc:      locales.SysEmptyRecycleDesc,
		Category:  locales.QuickSysCategory,
		Dangerous: true,
		Keywords:  []string{"清空回收站", "清空资源回收筒", "清空資源回收筒", "清理回收站", "qingkonghuishouzhan", "qkhsz", "empty recycle", "empty trash", "recycle"},
	},
	{
		ID:       SysOpenRecycleBinID,
		Title:    locales.SysOpenRecycleTitle,
		Desc:     locales.SysOpenRecycleDesc,
		Category: locales.QuickSysCategory,
		Keywords: []string{"回收站", "打开回收站", "資源回收筒", "開啟資源回收筒", "huishouzhan", "hsz", "recycle bin", "trash"},
	},
	{
		ID:       SysToggleMuteID,
		Title:    locales.SysToggleMuteTitle,
		Desc:     locales.SysToggleMuteDesc,
		Category: locales.QuickSysCategory,
		Keywords: []string{"静音", "切换系统静音", "切换静音", "取消静音", "靜音", "切換靜音", "jingyin", "jy", "mute", "unmute", "toggle mute"},
	},
	{
		ID:       SysToggleThemeID,
		Title:    locales.SysToggleThemeTitle,
		Desc:     locales.SysToggleThemeDesc,
		Category: locales.QuickSysCategory,
		Keywords: []string{"深色模式", "切换 Windows 深色/浅色模式", "浅色模式", "暗黑模式", "切换主题", "深色", "浅色", "切換主題", "shense", "qianshe", "dark mode", "light mode", "toggle theme", "darkmode"},
	},
	{
		ID:       SysFlushDNSID,
		Title:    locales.SysFlushDnsTitle,
		Desc:     locales.SysFlushDnsDesc,
		Category: locales.QuickSysCategory,
		Keywords: []string{"刷新dns", "刷新 DNS 缓存", "清理dns", "重新整理dns", "flushdns", "flush dns", "dns"},
	},
})

type commandReading struct {
	keyword string
	phonetic.Keys
}

func indexSystemCommands(commands []systemCommandDef) []systemCommandDef {
	for i := range commands {
		for _, keyword := range commands[i].Keywords {
			if phonetic.HasHan(keyword) {
				commands[i].readings = append(commands[i].readings, commandReading{keyword, phonetic.Read(keyword)})
			}
		}
	}
	return commands
}

// IsSystemCommand reports whether id is a built-in power or quick system command.
func IsSystemCommand(id string) bool {
	for _, cmd := range systemCommandCatalog {
		if cmd.ID == id {
			return true
		}
	}
	return false
}

// IsDangerousSystemCommand reports whether executing id should ask for a second
// confirmation when ConfirmDangerousCommands is enabled.
func IsDangerousSystemCommand(id string) bool {
	for _, cmd := range systemCommandCatalog {
		if cmd.ID == id {
			return cmd.Dangerous
		}
	}
	return false
}

// PowerCommandsProvider exposes built-in Windows power and quick system commands.
type PowerCommandsProvider struct {
	Settings Settings
}

func (PowerCommandsProvider) ID() string { return "power" }

func (p PowerCommandsProvider) Supports(q Query) bool {
	if q.Scope != ScopeAll || strings.TrimSpace(q.Text) == "" {
		return false
	}
	if p.Settings != nil && !p.Settings().EnableSystemCommands {
		return false
	}
	return true
}

func (p PowerCommandsProvider) Search(ctx context.Context, q Query, limit int) ([]model.Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if limit <= 0 || !p.Supports(q) {
		return nil, nil
	}
	lower := Normalize(strings.TrimSpace(q.Text))
	if lower == "" {
		return nil, nil
	}
	allowPrefix := len([]rune(lower)) >= 2 || hasNonASCII(lower)
	// Keep punctuation significant for system actions (e.g. g/j is not gj).
	var full, initials string
	if !strings.ContainsFunc(lower, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsSpace(r) }) {
		full, initials = phonetic.Query(lower)
	}
	var out []model.Result
	for _, cmd := range systemCommandCatalog {
		title := cmd.Title()
		score := scoreSystemCommand(lower, title, cmd.Keywords, allowPrefix)
		// Use prefix-only phonetic fallback so partial syllables inside a
		// longer word cannot promote an unrelated power command.
		if score == 0 && len(full) > 1 {
			for _, keys := range cmd.readings {
				if !phonetic.MatchesHan(lower, keys.keyword) {
					continue
				}
				if keys.Full == full || keys.Initials == initials {
					score = 8500
					break
				}
				if strings.HasPrefix(keys.Full, full) || strings.HasPrefix(keys.Initials, initials) {
					score = 6000
				}
			}
		}
		if score <= 0 {
			continue
		}
		out = append(out, model.Result{
			Entry: model.Entry{
				ID:       cmd.ID,
				Title:    title,
				Subtitle: cmd.Category() + " · " + cmd.Desc(),
				Kind:     model.Command,
				SourceID: "power",
			},
			Score: score,
		})
	}
	sort.Slice(out, func(i, j int) bool { return better(out[i], out[j]) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func scoreSystemCommand(query, title string, keywords []string, allowPrefix bool) int {
	best := 0
	check := func(candidate string, exactScore, prefixScore, containsScore int) {
		c := strings.ToLower(strings.TrimSpace(candidate))
		if c == "" {
			return
		}
		if c == query {
			if exactScore > best {
				best = exactScore
			}
			return
		}
		if allowPrefix && strings.HasPrefix(c, query) {
			if prefixScore > best {
				best = prefixScore
			}
			return
		}
		if len([]rune(query)) >= 2 && strings.Contains(c, query) {
			if containsScore > best {
				best = containsScore
			}
		}
	}
	check(title, 28000, 12500, 9000)
	for _, kw := range keywords {
		check(kw, 28000, 12000, 8500)
	}
	return best
}
