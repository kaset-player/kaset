# Kaset GUI Manual Smoke Test Checklist (v1)

This checklist covers every milestone acceptance criterion for `kaset-gui` (Fyne v2 desktop frontend) on Linux and Windows.

---

## M1 — Skeleton, Lock, Schema Guard, and Window State

- [ ] Launch `kaset-gui` from a clean terminal or desktop menu; confirm sidebar (`Search`, `Library`, `Rooms`, `Settings`), persistent bottom Player Bar, and toggleable Queue/Lyrics side panel render cleanly.
- [ ] Resize the window, switch to `Library`, close via window X or `Ctrl+Q`, and relaunch; confirm window size and last active screen are restored.
- [ ] With `kaset-gui` running, launch a second `kaset-gui` instance (or `kaset` TUI); confirm the second instance shows the lock dialog (`kaset is already running (kaset-gui, pid <pid>). Close it first.`) and exits cleanly.
- [ ] Create a test `XDG_DATA_HOME` with `kaset/meta.json` containing `"schema_version": 999`; launch `kaset-gui` against it; confirm the `Update Required` dialog appears, the app exits, and `meta.json` and `library.db` remain untouched.
- [ ] Run `kaset-gui` in an environment missing `mpv` or `yt-dlp` from `PATH`; confirm a GUI dialog (not only a terminal error) reports the missing tool.

---

## M2 — Search, Playback, External Video Window, and MPRIS

- [ ] Press `Ctrl+F` to focus Search; type a song/artist query and press Enter; confirm thumbnails load asynchronously without blocking list scrolling.
- [ ] Click **Play** on a search result; confirm audio plays via `mpv`, elapsed/total times update, and the bottom Player Bar displays thumbnail, title, and artist.
- [ ] Test **Space** (play/pause), **Seek** slider, **Volume** slider, **Next**, and **Previous**.
- [ ] Click the **Video** button on the Player Bar; confirm video opens in a separate `mpv` window and toggles back to audio-only seamlessly.
- [ ] On Linux, confirm media keys and MPRIS clients (e.g. `playerctl -l`, QuickShell, GNOME/KDE media widget) detect `org.mpris.MediaPlayer2.kaset-gui` (`Kaset GUI`) and control Play/Pause/Next/Previous.

---

## M3 — Queue, Library, Downloads, and Lyrics

- [ ] Add multiple tracks to the Queue; open the side panel (`Q` button) and verify Queue reordering/removal, **Shuffle**, and **Clear**.
- [ ] Play a track that has a local `.lrc` or `.txt` lyrics sidecar; switch the side panel to **Lyrics** and confirm lyrics appear.
- [ ] In **Library → Playlists**, create a playlist, add tracks from Search, toggle **Keep Offline**, and export M3U; close `kaset-gui`, open `kaset` TUI, and verify the playlist and tracks are identical (and vice versa).
- [ ] Import a YouTube / YouTube Music playlist by URL, run **Sync**, and verify tracks appear.
- [ ] Trigger a track download from Search and verify live progress in **Library → Local Music & Downloads**, plus the `[Downloaded]` marker in Search.
- [ ] Add a local music folder, click **Rescan**, toggle **Search local library only** in Search, and confirm `[Local]` tracks appear and play.

---

## M4 — Rooms, Syncplay Local Matching, External URL Approval, and Chat

- [ ] Save a `kaset-server` URL in **Rooms**, load the Lobby, and create or join a room.
- [ ] Join the same room from a second client; verify synchronized play/pause/seek/next, member list with Host badge, and permission-aware disabled Player Bar controls for non-hosts.
- [ ] Add a local track to the room on a peer that has the same file indexed locally; verify the Syncplay `[Local]` (or probable match approval button) works.
- [ ] Queue an untrusted external media URL (`https://...`); confirm an explicit approval dialog appears and the URL is **never** opened silently until **Trust & Open** is clicked.
- [ ] Switch away from Rooms (or to Events/Members) and receive chat messages from another client; confirm the sidebar displays `Rooms (N)` unread badge, Chat caps history at the last 50 messages, and opening the Chat tab clears the unread badge.
- [ ] Connect to an older server (below `warn_below_peer`) and verify the outdated-server warning appears in **Events**.
- [ ] Leave the room and close `kaset-gui`; immediately open `kaset` TUI on the same machine and join the same room; confirm no device UUID conflict occurs.

---

## M5 — Settings, Cookies, i18n, Orphan Cleanup, and Updates

- [ ] Switch **Language** to `Türkçe (tr)`, restart `kaset-gui`, and inspect Search, Library, Rooms, Settings, Side Panel, and Player Bar; confirm no untranslated English keys or raw `gui.*` identifiers appear.
- [ ] Switch **Appearance** between `Follow System`, `Dark`, and `Light`; confirm live theme update and persistence across restarts.
- [ ] Configure `cookies_from_browser` (e.g. `firefox` / `chromium`); confirm status updates to `Connected (<browser>)`, **Library → My YouTube Playlists** populates, and age-restricted / login-gated downloads retry with browser cookies like the TUI.
- [ ] Run **Scan Orphan Downloads**; confirm confirmation prompt appears before any deletion and local music folders are never touched.
- [ ] Confirm **Updates** shows current status, links to GitHub Releases, exposes a user-clicked **Download & Install Update** button when an update is available (never auto-installs), and shares the 12-hour `update_state.json` window with `kaset` TUI.
- [ ] Verify **About** displays Version, Schema Version, Data Directory, and Config File.

---

## M6 — Packaging and Installation

- [ ] **Linux (Arch / Ubuntu):** Build `make dist-linux RELEASE=<ver>`, extract `packaging/kaset-gui-<ver>-linux-amd64.tar.gz`, run `sudo make install`, launch `kaset-gui` from the application launcher (`kaset-gui.desktop` + icon), and play a track.
- [ ] **Windows VM:** Run `Kaset-GUI-Setup-<ver>-x64.exe`, verify dependency checks (`mpv`, `yt-dlp`, `ffmpeg`), launch Kaset GUI without a console window (`-H=windowsgui`), play a track, and verify uninstalling leaves `%APPDATA%\kaset` / `%LOCALAPPDATA%\kaset` intact.
