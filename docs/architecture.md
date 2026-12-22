# Kaset Architecture Audit & Frontend Split Plan

This document audits the `kaset` repository prior to splitting the shared domain core (`internal/core/...`) from the user-interface frontends (`kaset` TUI/CLI and the upcoming Fyne-based `kaset-gui`).

---

## 1. Current Package Map & UI Dependency Audit

| Package | Role Today | Imports UI / Terminal Packages? |
|---|---|---|
| `cmd/kaset` | Binary entry point; configures Windows bundled tool `PATH`, initializes `i18n`, runs `internal/cli` | Indirectly via `internal/cli` -> `internal/tui` |
| `internal/cli` | Cobra CLI subcommands (`search`, `play`, `download`, `playlist`, `library`, `clean`, `lyrics`, `thumbnail`, `doctor`, `room`, `update`, `version`) and default TUI launch | **Yes** — imports `github.com/spf13/cobra` and `internal/tui` |
| `internal/tui` | Interactive terminal UI, mouse/layout engine, themes, terminal cell-size `ioctl` (`TIOCGWINSZ`), and Kitty/Sixel/Symbols preview screen | **Yes** — imports `github.com/charmbracelet/bubbletea`, `github.com/charmbracelet/lipgloss`, and `github.com/charmbracelet/x/ansi` |
| `internal/app` | Use-case coordinator facade over domain packages | **Partial** — `internal/app/thumbnail.go` exposes `RenderThumbnail`, which dispatches to terminal escape sequence encoders (`symbols`, `kitty`, `sixel`). No Bubble Tea or lipgloss imports. |
| `internal/thumb` | Downloads & caches YouTube JPEG thumbnails (`cache.go`) **and** encodes terminal escape sequences (`render.go`: ANSI half-blocks, Kitty graphics protocol, Sixel) | **Partial** — `render.go` generates terminal-specific escape sequences (though it does not import external UI libraries). |
| `internal/config` | XDG / Windows paths, `config.toml` loading and atomic UI setting updates, device `client-id`, saved `room_servers.json`, `trusted_media.json` | No |
| `internal/download` | `yt-dlp` audio download orchestration, `ffprobe` verification, progress parsing, per-track file locking | No |
| `internal/i18n` | Embedded `en.toml` / `tr.toml` catalog and OS locale detection | No |
| `internal/library` | `modernc.org/sqlite` store and embedded SQL migrations (`0001_init.sql`, `0002_local_media.sql`) | No |
| `internal/localmedia` | Local folder scanner, `ffprobe` metadata reader, and Syncplay-style room track matcher | No |
| `internal/mpris` | Linux D-Bus `org.mpris.MediaPlayer2` server | No (hardcodes `"kaset"` identity and bus suffix) |
| `internal/platform` | OS file locking (`flock` on Linux, `LockFileEx` on Windows) | No |
| `internal/player` | `mpv` subprocess lifecycle, Unix socket / Windows named pipe JSON IPC, room video OSC bindings | No |
| `internal/queue` | Generic playback queue (`prev`/`next`, shuffle, repeat) | No |
| `internal/room` | `kaset-server` HTTP/JSON client, lobby directory client, external media host validation | No |
| `internal/update` | Ed25519 manifest & artifact signature verification, 12-hour cached check state, self-update installer | No (hardcodes `kaset` binary path in tar extraction and install-kind detection) |
| `internal/version` | Build-time version string (`version.Number`) | No |
| `internal/youtube` | `yt-dlp` process runner, search, video metadata, public & browser-authenticated playlists, audio prefetch | No |

---

## 2. Where Core Subsystems Live Today

- **mpv process / IPC control:**
  - Process launch, Unix domain socket (`internal/player/ipc_linux.go`) and Windows named pipe (`internal/player/ipc_windows.go`), JSON IPC request/event loop: `internal/player/session.go`.
  - Property & playback commands (`loadfile`, `pause`, `time-pos`, `duration`, `seek`, `volume`, `show-text`, `seeking`, `seekable`): `internal/player/player.go`.
  - Video window room keybindings (`room-input.conf`, `script-message kaset-room-control`): `internal/player/room_controls.go`.
  - Launch argument assembly (`--ytdl`, equalizer `--af-add`, `--pause`, `--keep-open`, `--start`) and interactive session wrapper: `internal/app/playback.go` and `internal/app/play.go`.
- **Room client (`kaset-server` connection):**
  - HTTP/JSON protocol client, lobby directory, ReadyGate signaling, and SSRF/host validation for external URLs: `internal/room/{client.go,directory.go,external.go,protocol_aliases.go}`.
  - Room sync loop, drift correction, seamless audio/video handoff, chat OSD overlay, local-track room matching, and single-room-session socket/mutex lock: `internal/app/{room.go,room_session.go,room_playback.go,room_chat_overlay.go,room_local_match.go,room_servers.go,room_lock_linux.go,room_lock_windows.go}`.
- **Downloads:**
  - `yt-dlp` download execution, progress line parser, audio verification, and per-video lockfile: `internal/download/{download.go,progress.go}`.
  - Concurrency slot limiting, library state transitions (`BeginDownload`, `FinishDownload`, `FailDownload`), public-first then browser-cookie fallback, and orphan cleanup: `internal/app/{download.go,clean.go}` + `internal/library/{download.go,clean.go}`.
- **Playlists & local library:**
  - SQLite persistence and M3U/offline sync state: `internal/library/{library.go,playlist.go,remote.go,local_media.go}`.
  - Use-case wrappers and offline worker pool: `internal/app/{playlist.go,remote.go,local_media.go,lyrics.go}`.
- **YouTube Music / account playlist import & cookies:**
  - `cookies_from_browser` validation in `internal/config/settings.go` (Kaset never reads browser cookie stores itself; it passes `--cookies-from-browser` to `yt-dlp`).
  - Browser-authenticated account playlist listing, temporary profile copy helpers, and room playlist resolution: `internal/youtube/{account_playlist.go,browser_temp_linux.go,browser_temp_windows.go,playlist.go,room_playlist.go}` and 24-hour metadata cache in `internal/app/account_playlist.go`.
- **Prev/next cache and preloading:**
  - Playback queue ordering/shuffle/repeat: `internal/queue/queue.go`.
  - Room current/previous/next background audio prefetcher (`yt-dlp` into temporary session cache directory): `internal/app/room_audio_cache.go`, `internal/youtube/prefetch.go`, and `internal/config/cache.go`.
- **MPRIS:**
  - D-Bus `org.mpris.MediaPlayer2` & `org.mpris.MediaPlayer2.Player` export: `internal/mpris/mpris.go`, bridged via `internal/app/media.go` (`RunMedia`).
- **Update check & self-update:**
  - Ed25519 verification, ETag + 12-hour `update_state.json` throttle, and atomic binary replacement: `internal/update/{manifest.go,checker.go,state.go,install.go,apply_unix.go,apply_windows.go}` and `internal/app/update.go`.
- **Config / data paths:**
  - XDG Base Directory / Windows `APPDATA` & `LOCALAPPDATA` resolution (`config.toml`, `library.db`, `thumbs/`, `kaset.log`, runtime dir): `internal/config/{settings.go,paths.go,cache.go,ui_save.go,room_servers.go,trusted_media.go}`.
- **Device UUID (`client-id`):**
  - Persistent random UUID seed in `<config-dir>/client-id` with per-origin HMAC-SHA256 derivation (`RoomIdentity.ForOrigin`): `internal/config/{client_id.go,client_file_linux.go,client_file_windows.go}`.

---

## 3. Core / Frontend Tangles to Resolve

1. **Terminal thumbnail rendering in core packages:**
   - `internal/thumb/render.go` (`Square`, `Symbols`, `Kitty`, `Sixel`) and `internal/app/thumbnail.go` (`app.RenderThumbnail`) generate ANSI, Kitty, and Sixel terminal escape sequences.
   - *Resolution:* Keep only HTTP fetching, validation, and disk caching in `internal/core/thumb` (exposing raw bytes, cached file path, and decoded `image.Image` from `internal/core/app`), and move terminal rendering (`Square`, `Symbols`, `Kitty`, `Sixel`, `RenderThumbnail`) into `internal/tui`.
2. **Direct mpv IPC coupling in `app` and `tui`:**
   - `internal/app/playback.go`, `internal/app/play.go`, `internal/app/room_playback.go`, and `internal/app/room_chat_overlay.go` construct mpv CLI flags and call `player.Session` / `player.Player` IPC methods directly.
   - `internal/tui/dashboard.go` imports `internal/player` directly to check `player.ErrMediaUnavailable`.
   - *Resolution:* Define a backend-agnostic `player.Player` interface (`PlayerState`, `PlayerEvent`, `Options`, `ErrMediaUnavailable`) in `internal/core/player`, encapsulate all mpv process/IPC/input-conf details inside `MPVPlayer`, add `FakePlayer` for unit tests (including room-sync tests), and re-export `app.ErrMediaUnavailable` so frontends do not depend on mpv details.
3. **Frontend-hardcoded MPRIS and update logic:**
   - `internal/mpris/mpris.go` hardcodes bus name `org.mpris.MediaPlayer2.kaset` and `Identity: "kaset"`.
   - `internal/update` and `internal/app/update.go` assume a single `"kaset"` frontend when looking up manifest artifacts, detecting `/usr/bin/kaset`, and extracting `bin/kaset` from tarballs.
   - *Resolution:* Parameterize MPRIS setup with frontend bus suffix and identity (`org.mpris.MediaPlayer2.kaset` vs `org.mpris.MediaPlayer2.kaset-gui`). Parameterize update checks by frontend name and per-frontend release asset keys while keeping a single shared `update_state.json` (`checked_at` / notification throttle) so both frontends do not nag within the same 12-hour window.
4. **Shared data directory schema guard & single-active-frontend lock:**
   - Currently SQLite migrations run automatically on `library.Open`, with no `meta.json` (`schema_version` + `written_by`) guard preventing an older frontend binary from mutating a data directory written by a newer frontend.
   - Currently only room sessions take an OS lock (`@kaset-room-session-v1` / `Global\KasetRoomSessionV1`), rather than a single-active-frontend lock preventing `kaset` (TUI / `play` / `room`) and `kaset-gui` from running playback or room sessions concurrently on the same device UUID.
   - *Resolution:* Add `internal/core/appdata` (`meta.json` schema version check returning a typed `*appdata.NewerSchemaError` before any data modification) and `internal/core/lock` (exclusive `flock` / `LockFileEx` lockfile storing PID, frontend name, and start time with stale-lock takeover).
5. **Windows bundled tool `PATH` configuration in `cmd/kaset`:**
   - `cmd/kaset/tools_{linux,windows}.go` configures `PATH` for `<exe_dir>/tools`, WinGet Links, and `MPV Player`.
   - *Resolution:* Move `ConfigureToolPath()` into `internal/core/platform` so both `cmd/kaset` and `cmd/kaset-gui` share identical startup tool discovery alongside `app.MissingPlaybackTools()`.

---

## 4. Target Repository Layout & Adaptations

```text
cmd/kaset/                  TUI + CLI entry point
cmd/kaset-gui/              GUI entry point (stub main for now; Fyne UI in follow-up task)
internal/core/
  app/                      Frontend-agnostic application service & event types
  appdata/                  Shared data directory meta.json & schema_version guard
  config/                   XDG/Windows paths, config.toml, client-id, room servers, trusted media
  download/                 yt-dlp audio download, verification, progress parser, per-track lock
  i18n/                     Embedded EN/TR localization catalog & OS locale detection
  library/                  SQLite store & embedded SQL migrations
  localmedia/               Local music folder scanner, ffprobe reader, Syncplay matcher
  lock/                     Single-active-frontend lockfile (flock / LockFileEx + stale takeover)
  mpris/                    Parameterized D-Bus MPRIS2 server (per-frontend bus name & identity)
  platform/                 OS file locking primitives & Windows tool PATH discovery
  player/                   Player interface, PlayerState, PlayerEvent, FakePlayer, MPVPlayer
  queue/                    Generic playback queue
  room/                     kaset-server HTTP/JSON client & directory
  thumb/                    Thumbnail HTTP fetcher & disk cache (bytes/paths/image.Image only)
  update/                   Ed25519 manifest verifier, shared 12h check state, per-frontend assets
  version/                  Shared release version constant injected at build time
  youtube/                  yt-dlp runner, search, playlists, account playlists, audio prefetch
internal/cli/               Cobra CLI subcommands (part of kaset binary; launches internal/tui)
internal/tui/               Bubble Tea UI & terminal thumbnail renderers (Symbols, Kitty, Sixel)
internal/gui/               Reserved for future Fyne GUI frontend (out of scope for this task)
```

### Adaptations from Default Proposal

- **`internal/cli` stays outside `internal/core`:** Because `internal/cli` depends on `spf13/cobra` and launches `internal/tui` (both for default interactive `kaset` and `kaset thumbnail`), keeping `internal/cli` next to `internal/tui` ensures `internal/core/...` has zero CLI or TUI dependencies and `kaset-gui` does not pull in Cobra or Bubble Tea.
- **`internal/core/i18n` and `internal/core/version` live inside `internal/core`:** The repository already includes full EN/TR localization (`v0.3.1`). Keeping `i18n` and `version` inside `internal/core` allows core errors, CLI/TUI views, and the upcoming GUI to share one translation catalog and one build-time version source (`github.com/kaset-player/kaset/internal/core/version.Number`).
