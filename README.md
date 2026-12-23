<div align="center">
  <img src="assets/brand/source.png" width="96" height="96" alt="FluentLauncher Logo" />
  <h1>FluentLauncher</h1>
  <p><strong>A fast, native, keyboard-first launcher for Windows 11.</strong></p>
  <p>
    <a href="https://github.com/FluentLauncher/FluentLauncher/releases/latest">
      <img src="https://img.shields.io/github/v/release/FluentLauncher/FluentLauncher?style=flat-square&label=Release" alt="Latest Release" />
    </a>
    <img src="https://img.shields.io/badge/Platform-Windows%2011%20x64-0078D4?style=flat-square" alt="Platform: Windows 11 x64" />
    <a href="https://github.com/FluentLauncher/FluentLauncher-plugins">
      <img src="https://img.shields.io/badge/Plugins-Official%20Marketplace-107C10?style=flat-square" alt="Official Plugin Marketplace" />
    </a>
  </p>
  <p>
    <strong>English</strong> · <a href="README.zh-CN.md">简体中文</a>
  </p>
  <p>
    <a href="https://github.com/FluentLauncher/FluentLauncher/releases/latest"><strong>Download Latest Release</strong></a>
    &nbsp;·&nbsp;
    <a href="https://github.com/FluentLauncher/FluentLauncher-plugins">Official Plugins</a>
    &nbsp;·&nbsp;
    <a href="https://github.com/FluentLauncher/FluentLauncher/issues">Report an Issue</a>
  </p>
</div>

---

FluentLauncher is a lightweight, single-file native launcher designed to feel right at home on Windows 11. Launch apps, find files, switch windows, run quick tools, and extend your workflow with official plugins — all without leaving your keyboard, and without WebView or .NET runtime overhead.

## Highlights

- **Unified Instant Search** — Find installed apps, local files, open windows, Windows settings, custom bookmarks, and web searches from one bar. Supports Chinese Pinyin and initials, custom aliases, pinning, hiding, and usage-based ranking.
- **Built-in Quick Tools** — Built-in calculator (`=1+2`), date & time arithmetic (`date +3d`, `timestamp`, `week`, `days`), `uuid`, random numbers (`rand 1-100`), and password generator (`pass 16`), each individually configurable.
- **Fast File Search** — Incremental local folder indexing out of the box, plus optional [Everything](docs/everything.md) integration for instant whole-disk search.
- **Native Windows 11 Design** — True transparent rounded surfaces with Windows native Mica, Acrylic blur, solid, gradient, or custom wallpaper backgrounds. Adapts to system light/dark themes and respects Windows motion preferences.
- **Keyboard-First Control** — Global hotkey invocation, customizable shortcuts with conflict management, and a `Ctrl+K` action panel with `Alt+1`–`Alt+9` instant triggers.
- **Edge Volume Control** — Scroll along the screen edge to adjust system volume with a clean, non-intrusive HUD overlay that never steals focus.
- **Official Plugin Marketplace** — Browse, install, and update signed plugins directly inside Settings without bloating the core app:
  - **English Dictionary & Vocab** — Offline 80,000-word dictionary, 9-language translation, AI TTS & writing polish, global selection lookup, and SM-2 flashcard review.
  - **Screenshot & Pin** — Region capture, annotations, scrolling stitch, MP4/GIF recording, OCR, pixel magnifier, and screen pinning.
  - **Clipboard History** — In-memory clipboard search cleared automatically on exit.
  - **Dev Tools** — Offline JSON formatter, Base64/URL codecs, regex matcher, hashes, and color converter.
- **Signed In-Place Updates** — Portable single EXE with background update checks, cryptographic verification, and one-click in-place upgrades across Stable and Preview channels.
- **Multi-Language UI** — Ships with English, Simplified Chinese (`简体中文`), and Traditional Chinese (`繁體中文`), following your system language automatically.

## Quick Start

1. Download `FluentLauncher.exe` from the [Latest Release](https://github.com/FluentLauncher/FluentLauncher/releases/latest).
2. Keep the filename `FluentLauncher.exe` and run it directly. For in-place updates, choose a writable folder whose parent is also writable.
3. Press `Alt+Space` to open search. Try `=12*8` and press `Enter` to copy the result. If the shortcut is taken, choose **Show Search** from the tray to see the fallback key or change it in **Settings → Keyboard shortcuts**.
4. Type `tool` to see enabled tools. Install plugins in **Settings → Plugin marketplace**. For example, enable **Screenshot & Pin** and type `screenshot` to see its actions.
5. Go to **Settings → Other → Software updates**, choose **Stable** or **Preview / Nightly**, and click **Check for updates**. When a new version is available, click **Update and restart**.

### Essential Shortcuts

| Shortcut | Action |
| --- | --- |
| `↑` / `↓` | Move selection |
| `Enter` | Open selected item / execute command |
| `Ctrl+K` or `Shift+F10` | Open action menu (`Alt+1`–`Alt+9` for quick actions) |
| `Esc` | Close action menu or dismiss launcher |

> All shortcuts are customizable in **Settings → Shortcuts**.

## System Requirements

- **OS**: Windows 11 (x64)
- **Runtime**: None (self-contained native executable)

## Privacy & Local Data

FluentLauncher is local-first:

- Settings, index, themes, and installed plugins stay on your machine under `%LOCALAPPDATA%\FluentLauncher`.
- Search learning stores up to 2,000 normalized search term and opened item pairs locally. Turn it off in General or reset learning data in Other. Diagnostic logs omit query text. Enabled plugins may receive queries according to their search settings.
- Official plugin packages and app updates are cryptographically verified before installation.

## Documentation & Ecosystem

- [Official Plugins & SDK](https://github.com/FluentLauncher/FluentLauncher-plugins) — Official plugins, Go SDK, and starter template for third-party plugins
- [Search & Quick Tools](docs/search-tools.md) — Configuring built-in tools and triggers
- [Unified Shortcuts](docs/shortcuts.md) — Key bindings, conflicts, and plugin commands
- [Everything Integration](docs/everything.md) — Connecting Everything for instant file search
- [Changelog](CHANGELOG.md) — Release history and notable changes
