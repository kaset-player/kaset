English | [Türkçe](README.tr.md)

# kaset

Run `kaset version` or `kaset --version` to check the installed version.

Personal YouTube and local music player / downloader for the terminal.

## Client installation

Download packages from the **Assets** section on the [Releases](https://github.com/kaset-player/kaset/releases) page.

For **Linux**, pick the archive matching your architecture and extract it into a separate folder. Running `make install` inside the archive installs the prebuilt binary to `/usr/local/bin/kaset`. To install without root privileges, run `make install PREFIX="$HOME/.local"`. On startup, Kaset checks `PATH` for `mpv`, `yt-dlp`, `ffmpeg`, and `ffprobe`. Install these tools from your distribution's package manager. Run `kaset doctor` for versions and details.

For **Windows x64**, run the release's `Kaset-Setup-*-x64.exe` installer. Internet access is required for initial setup. The installer checks for existing `mpv`, `yt-dlp`, and `FFmpeg`/`ffprobe` installations first, downloading and SHA-256-verifying only the missing tools (along with `Deno` and the Vulkan loader when needed). Kaset launches from the Start Menu and can be removed via **Settings → Apps**. Tools are kept inside Kaset's own install directory — no WinGet or Microsoft Store installation is required.

## Frontends (`kaset` and `kaset-gui`)

`kaset` (TUI/CLI) and `kaset-gui` (desktop GUI, currently a stub package in preparation) are separate packages that share one Go core (`internal/core`) and one configuration/data directory; both can be installed side by side, and only one playback/room frontend runs at a time (non-playback CLI commands such as `kaset version`, `kaset doctor`, and `kaset update` remain usable at any time). Uninstalling either package leaves your shared configuration, playlists, and downloaded music intact.

## Building and usage

Build with Go 1.26 or later using `make build`. Searching and YouTube playback require `yt-dlp`, playback requires `mpv`, and downloading/local tags require `ffmpeg` and `ffprobe`. Embedding cover art into Opus files requires `mutagen` in the Python environment used by `yt-dlp`.

```sh
./bin/kaset doctor
./bin/kaset                          # Terminal UI
./bin/kaset search 'lofi hip hop'
./bin/kaset play 'https://music.youtube.com/watch?v=-JdkeI1xDJk'
./bin/kaset download --format m4a -- -JdkeI1xDJk
./bin/kaset library add-folder ~/Music
./bin/kaset library scan
./bin/kaset library search 'ambient'
./bin/kaset playlist create 'Evening'
./bin/kaset playlist add 'Evening' -- -JdkeI1xDJk
./bin/kaset playlist export 'Evening' > evening.m3u
./bin/kaset clean                    # Lists removable orphan downloads
```

Open the thumbnail prototype with `./bin/kaset thumbnail -- -JdkeI1xDJk`. The main dashboard limits cover art to 16 × 8 cells on the top right. Press `?` for context-sensitive keyboard shortcuts. On desktop sessions, `playerctl --player=kaset play-pause` is supported.

## Configuration

Create `$XDG_CONFIG_HOME/kaset/config.toml` (defaults to `~/.config/kaset/config.toml` when unset):

```toml
music_dir = "~/Music/kaset"
audio_format = "opus"
max_parallel_downloads = 2
search_limit = 20

[ui]
language = "auto" # auto, en, tr
theme = "default" # default, dark, light, high-contrast

[local_media]
share_hash = true # Include SHA-256 in room descriptors for exact matching

[thumbnails]
protocol = "auto" # Colored blocks on the main dashboard, or off

[player]
volume = 70
equalizer = "flat" # flat, bass, vocal, treble
mpv_extra_args = []
```

`doctor` lists active XDG paths. `clean --yes` deletes listed orphan downloads (local music folders are never touched). Removing a track from a playlist keeps the audio file on disk. You can also switch theme and language live inside the **7 → Settings** tab with `Enter`.

### Optional YouTube session for downloads

After signing into YouTube in your local browser, add the following to `config.toml`:

```toml
[youtube]
cookies_from_browser = "firefox"
```

Normal downloads are attempted anonymously first. If YouTube reports that sign-in or age verification is required, Kaset retries once instructing `yt-dlp` to use your selected browser profile (for example `firefox:Default`). Kaset never writes cookies to a separate file and never sends them to a room server. Remove or clear the setting to disable this feature.

### YouTube account playlists

With the same browser setting, you can use **Playlists → My YouTube**. Press `R` for initial load and manual refresh. Kaset caches playlist titles and IDs locally for 24 hours. Opening a playlist fetches its tracks from YouTube. Press `d` to queue the selected track or `D` to download all tracks in the open playlist. While in a room, press `e` for the selected track or `E` for all visible tracks.

If YouTube is open in a non-container tab in Zen or Firefox and Kaset only shows Liked Videos and Watch Later, append `::none` to `cookies_from_browser` and press `R`. If YouTube is open in a container, use `::ContainerName`.

### Adding private and unlisted playlists to a room

In the **Together** tab, press `p` and paste a YouTube playlist link. Kaset tries anonymously first; if sign-in is required, it resolves the playlist locally using your browser profile. Press `Esc` to cancel resolving.

Ordered video IDs and track metadata are sent to the room (queue limit: 200 tracks). If a member cannot open a private track, only that device shows a warning and waits for the next track without leaving the room.

When video is enabled in Together mode, `mpv` displays up to 100 characters of new chat messages for 3 seconds. Disable this overlay by setting `room_chat_overlay = false` under `[player]` in `config.toml`.

## Lyrics and equalizer

Place a `.lrc` or `.txt` file with the same base name next to a local audio file. `kaset lyrics /path/to/song.opus` displays its contents (downloaded tracks can also be queried by video ID). Equalizer presets are configured via `player.equalizer`.

## Arch package

Run `bash packaging/source.sh` to generate the local source tarball and SHA-256 checksum, then build with `cd packaging && makepkg`. The package includes Bash, Zsh, and Fish completions.

## Internet listening rooms

Hosting and joining rooms requires a [kaset-server](https://github.com/kaset-player/kaset-server) instance.

### Interface

1. Press **Esc** to leave the search box and open **6 → Together**. Press **a** to save a server address and optional display name.
2. Select a saved server and press **Enter**. Confirm your username when connected, then select a room and press **Enter** (locked rooms prompt for a password). Press **c** to create a room, **r** to refresh.
3. Leaving the password empty creates a public room. For adding tracks and playback control, choose **1** (host) or **2** (everyone) separately.
4. Press **/** to search while in a room. In Search or Library, **e** adds the selected track to the room queue. In **3 → Playlists**, **e** adds one track and **E** (`Shift+e`) adds the entire open playlist. On the playlist list, **e** adds the whole selected playlist.
5. Members with playback control use **Space** to play/pause, **n** for next, **b** for previous, and **s** to shuffle the upcoming queue. QuickShell and `playerctl` expose the same controls with track title, artist, and album metadata. Press **l** to leave; host privileges transfer to the longest-present member (or after ~25 seconds on disconnect).

Press **l** in the room list to return to saved servers, or **i** to change your username. Server URLs, display names, and last usernames are saved in `kaset/servers.json` under your XDG config directory. Room passwords and creation keys are kept only in memory for the session.

Press **u** to open the **Members** view. The host can select a member, press **x**, and confirm with **y → Enter** to kick them (blocking rejoin by the same client ID or username while the room remains open). Kaset derives a distinct client ID per server and allows at most one active room session per machine on Linux.

In the room queue, select a track and press **a** to insert a YouTube track or playlist after it, or press **i** to mark an insertion point for **e** / **E** from Search or Playlists.

Press **3 → Playlists → c** to create a streaming-only playlist without downloads.

In the room queue, select a pending track and press **x** to remove it, or **z** to clear the pending queue (requires playback control, confirm with **y → Enter**).

While playing in a room, the client prefetches the next and previous tracks into a temporary disk cache (32 MiB cap per track) and cleans temporary files on normal exit.

Rooms and queues are held in memory; a room disappears when the last member leaves.

## License

MIT License. See [LICENSE](LICENSE) for details.

### Schrödinger's Clause

> Not legally binding, purely for fun. This clause does not replace or modify the
> MIT License; if they conflict, the MIT text in `LICENSE` wins.

Until you run it, this software is both working and broken. Launching it
collapses the wave function and fixes its state. A bug you have not observed does
not exist; a bug you have observed is an issue, and opening it is on you.
