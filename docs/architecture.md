# Kaset Architecture

Kaset is structured as a shared, UI-free Go core (`internal/core/...`) consumed by two independent frontends that can be installed side by side:

- **`kaset`** (`cmd/kaset` → `internal/cli` + `internal/tui`): Terminal UI (Bubble Tea) and command-line interface (Cobra).
- **`kaset-gui`** (`cmd/kaset-gui` → `internal/gui`): Desktop GUI frontend built with Fyne v2 (`fyne.io/fyne/v2 v2.8.5`) over the same `internal/core/...` services and shared data directory.

Neither frontend imports the other, and `internal/core/...` imports zero terminal, CLI, or GUI libraries (`bubbletea`, `lipgloss`, `fyne`, `cobra`).

---

## 1. Final Repository Layout

```text
cmd/kaset/                  TUI + CLI binary entry point
cmd/kaset-gui/              Desktop GUI binary entry point (Fyne v2)
internal/core/
  app/                      Frontend-agnostic application service, playback session wrapper, & channel events
  appdata/                  Shared data directory meta.json & schema_version compatibility guard
  config/                   XDG / Windows paths, config.toml, client-id (device UUID), room_servers, trusted_media
  download/                 yt-dlp audio download orchestration, ffprobe verification, progress parser, per-track lock
  i18n/                     Embedded EN/TR localization catalog & OS locale detection (shared by core, TUI, CLI, GUI)
  library/                  modernc.org/sqlite store & embedded SQL migrations (0001_init.sql, 0002_local_media.sql)
  localmedia/               Local music folder scanner, ffprobe metadata reader, Syncplay track matcher
  lock/                     Single-active-frontend exclusive lockfile (flock / LockFileEx + stale PID takeover)
  mpris/                    Parameterized D-Bus MPRIS2 server (per-frontend bus name & Identity)
  platform/                 OS file locking primitives & Windows bundled/system tool PATH discovery
  player/                   Player interface, PlayerState, PlayerEvent, MPVPlayer (JSON IPC), and FakePlayer
  queue/                    Generic playback queue (prev/next, shuffle, repeat)
  room/                     kaset-server HTTP/JSON client, lobby directory, external URL host validation
  thumb/                    Thumbnail HTTP fetcher & disk cache returning JPEG bytes, file paths, or image.Image
  update/                   Ed25519 manifest/package verifier, shared 12h check state, per-frontend asset lookup
  version/                  Shared release version constant (version.Number) injected at build time
  youtube/                  yt-dlp runner, search, playlists, browser-authenticated account playlists, audio prefetch
internal/cli/               Cobra CLI subcommands (part of kaset; launches internal/tui when run interactively)
internal/tui/               Bubble Tea terminal UI & terminal thumbnail renderers (Symbols, Kitty, Sixel)
internal/gui/
  app/                      Fyne app lifecycle, startup guards (lock/schema/tools), custom theme, window state, shell
  assets/                   Embedded procedural PNG application icon and placeholder cover artwork
  bridge/                   Core-to-UI goroutine bridge (fyne.Do dispatch), playback controller, downloads, lyrics, MPRIS
  ui/
    playerbar/              Persistent bottom player bar view model & view (thumbnail, transport, seek, volume, video)
    search/                 YouTube + local library search screen, async thumbnail loading, row actions & badges
    sidepanel/              Toggleable Queue (personal or room) and local .lrc/.txt Lyrics side panel
    library/                Playlists (local/offline/YouTube import/sync/M3U), YouTube Account Playlists, Local Folders & Downloads
    rooms/                  Lobby/create/join, member permissions, Syncplay local markers, external URL approval, Events & 50-msg Chat
    settings/               Language (EN/TR/auto), theme, music_dir, default server, browser cookies, orphan cleanup, updates & About
packaging/
  dist-linux.sh             Builds kaset (CGO_ENABLED=0 amd64/arm64) and kaset-gui (CGO_ENABLED=1 native) Linux tarballs
  linux/                    Per-frontend tarball Makefiles, kaset-gui.desktop, and kaset-gui.png (256x256 icon)
  windows/                  Builds Kaset-Setup (CGO_ENABLED=0) and Kaset-GUI-Setup (CGO_ENABLED=1, -H=windowsgui) x64 installers
docs/
  architecture.md           System & frontend architecture guide
  gui-smoke-test.md         Manual smoke-test checklist covering M1–M6 acceptance criteria
```

---

## 2. Subsystem Map

| Subsystem | Package(s) | Notes |
|---|---|---|
| Playback contract & `mpv` IPC | `internal/core/player` | `Player` interface (`Load`, `Play`, `Pause`, `SetPaused`, `Seek`, `SeekTo`, `SetVolume`, `Stop`, `ShowText`, `RefreshState`, `State`, `Events`, `Close`). `MPVPlayer` (`mpv.go`, `ipc_linux.go`, `ipc_windows.go`) encapsulates all `mpv` flags, sockets/named pipes, and `room-input.conf` bindings. `FakePlayer` (`fake.go`) backs deterministic unit, room-sync, and GUI view-model tests. |
| Room client & sync | `internal/core/room`, `internal/core/app/room*.go` | Connects to `kaset-server`, manages ReadyGate, drift seek correction, audio/video handoff, chat OSD via `Player.ShowText`, and Syncplay local-track matching. Streams `RoomEvent` (`status`, `state`, `chat`) over plain Go channels or callbacks. |
| Prev/next cache & preloading | `internal/core/queue`, `internal/core/app/room_audio_cache.go`, `internal/core/youtube/prefetch.go` | Generic playback queue plus background `yt-dlp` audio prefetcher for active/previous/next room tracks. |
| Downloads & orphan cleanup | `internal/core/download`, `internal/core/app/{download,clean}.go` | Concurrency-limited downloads, `DownloadEvent` channel streaming, public-first then browser-cookie fallback, and opt-in orphan cleanup (`local` tracks are never touched). |
| Playlists & SQLite library | `internal/core/library`, `internal/core/app/{playlist,remote,local_media,lyrics}.go` | Tracks, local folders, streaming/offline playlists, YouTube playlist import/sync, M3U export, playlist deletion, track badges, and `.lrc`/`.txt` sidecar lyrics. |
| YouTube account playlists & cookies | `internal/core/config/{settings,ui_save}.go`, `internal/core/youtube/account_playlist.go`, `internal/core/app/account_playlist.go` | Validates `cookies_from_browser`, passes `--cookies-from-browser` to `yt-dlp` without reading browser cookie databases directly, and caches playlist metadata for 24 hours. |
| Thumbnails | `internal/core/thumb`, `internal/tui/thumb_render.go`, `internal/gui/bridge` | Core fetches, validates, and caches raw JPEG bytes/paths (`thumb.Fetch`, `thumb.Load`). Terminal escape rendering lives in `internal/tui`; `kaset-gui` decodes JPEG bytes asynchronously in background goroutines and updates `canvas.Image` via `fyne.Do`. |
| Config, paths & device UUID | `internal/core/config` | XDG Base Directory / Windows `APPDATA` & `LOCALAPPDATA` paths, atomic `[ui]` / `music_dir` / `cookies_from_browser` / `servers.json` persistence, and persistent `client-id` seed with per-origin HMAC-SHA256 derivation. |
| Shared data schema guard | `internal/core/appdata` | Maintains `meta.json` (`schema_version`, `written_by`) in the shared data directory. Refuses with `*appdata.NewerSchemaError` (without touching `library.db` or `meta.json`) if written by a newer schema version; runs SQLite migrations when older. |
| Single active frontend lock | `internal/core/lock` | Exclusive `frontend.lock` (`flock` on Unix, high-offset `LockFileEx` on Windows) recording `pid`, `frontend`, and `started_at` with automatic stale-lock takeover when the recorded PID is dead. Non-playback CLI subcommands (`version`, `update`, `doctor`, `search`, etc.) do not acquire the lock. |
| MPRIS & update checks | `internal/core/mpris`, `internal/core/update`, `internal/core/app/{media,update}.go` | Per-frontend MPRIS bus name (`org.mpris.MediaPlayer2.kaset` vs `org.mpris.MediaPlayer2.kaset-gui`) and `Identity`. Update checks resolve per-frontend manifest artifacts while sharing `update_state.json` (`checked_at` and `notified_at`) so both frontends do not nag within the same 12-hour window. `kaset update` updates only `kaset`; `kaset-gui` triggers `ApplyFrontendUpdate` only on explicit user click. |

---

## 3. Desktop GUI Architecture (`internal/gui`)

- **Strict startup order (`internal/gui/app.Preflight`):**
  1. Acquire `lock` with frontend name `kaset-gui`.
  2. Validate `appdata` schema version (`meta.json`); on `*appdata.NewerSchemaError`, display a modal dialog and exit without touching data.
  3. Verify `mpv` / `yt-dlp` / `ffmpeg` / `ffprobe` availability; on missing tools, show a GUI dialog.
  4. Load config, apply saved language and theme, construct the `bridge.Bridge`, and open the Fyne window with remembered size and last screen (`gui_state.json`).
- **Threading model (`internal/gui/bridge`):**
  - Core operations (network, SQLite, `yt-dlp`, `mpv`, `thumb.Load`) never run on the Fyne UI thread; they execute via `Bridge.Go(...)`.
  - All widget mutations dispatch back to the Fyne main loop via `Bridge.UI(...)` (`fyne.Do` in production; synchronous/serialized dispatcher in unit tests).
- **Video playback (v1):** Opens in a separate `mpv` window using the same `MPVPlayer` seam as the TUI (no `libmpv` or extra cgo beyond Fyne).

---

## 4. Documented Adaptations & Core Additions

1. **`internal/cli` remains outside `internal/core`:** `internal/cli` uses `spf13/cobra`, launches `internal/tui` for default interactive `kaset` and `kaset thumbnail`, and embeds `kaset-server/roomcmd` for `kaset room serve`. Keeping `internal/cli` as part of the `kaset` frontend keeps `internal/core` and `kaset-gui` free of CLI and server dependencies.
2. **`internal/core/i18n` and `internal/core/version` live inside `internal/core`:** Kaset already shipped full EN/TR localization in `v0.3.1`. All `[gui]` strings live in the same embedded `en.toml` / `tr.toml` catalog (verified for key and placeholder parity by unit tests).
3. **Core helpers added for `kaset-gui` (and reusable by `kaset`):**
   - `library.Store.DeletePlaylist` / `app.Service.DeletePlaylist`, local-track playlist membership support in `AddToPlaylist`/`RemoveFromPlaylist`, and `Service.TrackBadges`.
   - `config.SaveMusicDir`, `config.SaveBrowserCookies`, `config.SetDefaultRoomServer`, `Service.SaveMusicDir`, `Service.SaveBrowserCookies`, `Service.SetDefaultRoomServer`, `Service.About`, and `Service.ApplyFrontendUpdate`.
4. **Artifact key backwards compatibility:** For `"kaset"`, `update.ResolveArtifactFor` checks `kaset-<os>-<arch>` first and falls back to `<os>-<arch>` (`linux-amd64`, `linux-arm64`, `windows-amd64`) so manifests remain compatible with existing `v0.3.0`/`v0.3.1` clients, while `"kaset-gui"` resolves strictly `kaset-gui-<os>-<arch>`.
5. **Packaging & cgo:** `kaset` (TUI/CLI) remains `CGO_ENABLED=0` and cross-compiles cleanly to Linux `amd64`/`arm64` and Windows `amd64`. `kaset-gui` requires `CGO_ENABLED=1` for Fyne, so CI builds Linux `amd64` on `ubuntu-latest`, Linux `arm64` on `ubuntu-24.04-arm`, and Windows `amd64` (`-H=windowsgui`) on `windows-latest`.
