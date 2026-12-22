package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/library"
	"github.com/kaset-player/kaset/internal/core/localmedia"
	"github.com/kaset-player/kaset/internal/core/player"
	"github.com/kaset-player/kaset/internal/core/queue"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

// PlaybackQueue is an ordered collection of YouTube results.
type PlaybackQueue = queue.Queue[youtube.Result]

// Playback is one cancellable interactive playback session.
type Playback struct {
	player  *player.Player
	session *player.Session
	dir     string
}

// StartPlayback starts the locally available copy of a video or streams it.
func (s *Service) StartPlayback(ctx context.Context, id string, volume int) (*Playback, error) {
	return s.StartPlaybackAt(ctx, id, volume, PlaybackMode{})
}

// PlaybackMode describes the local display and resume state.
type PlaybackMode struct {
	Video, Paused bool
	Position      float64
}

// StartPlaybackAt starts playback with the requested local display and resume state.
func (s *Service) StartPlaybackAt(ctx context.Context, id string, volume int, mode PlaybackMode) (*Playback, error) {
	return s.startPlayback(ctx, id, volume, mode, false, "")
}

func (s *Service) startPlayback(ctx context.Context, id string, volume int, mode PlaybackMode, syncRoom bool, cachedPath string) (*Playback, error) {
	if localmedia.IsLocalID(id) {
		return s.startLocalPlayback(ctx, id, volume, mode, syncRoom)
	}
	valid, err := youtube.VideoID(id)
	if err != nil {
		return nil, err
	}
	db, err := openLibrary(ctx)
	if err != nil {
		return nil, err
	}
	track, err := db.TrackByID(ctx, valid)
	_ = db.Close()
	if err != nil && !errors.Is(err, library.ErrNotFound) {
		return nil, err
	}
	settings, err := loadSettings()
	if err != nil {
		return nil, err
	}
	source := playbackSource(valid, track.Path)
	if mode.Video {
		source = youtube.WatchURL(valid)
	} else if !regularFile(track.Path) && regularFile(cachedPath) {
		source = cachedPath
	}
	return startPlaybackSource(ctx, source, volume, mode, syncRoom, false, settings)
}

func (s *Service) startLocalPlayback(ctx context.Context, id string, volume int, mode PlaybackMode, syncRoom bool) (*Playback, error) {
	db, err := openLibrary(ctx)
	if err != nil {
		return nil, err
	}
	track, err := db.TrackByID(ctx, id)
	_ = db.Close()
	if err != nil {
		return nil, i18n.Errorf("app.local_track_not_found_err", err)
	}
	if track.Missing || !regularFile(track.Path) {
		return nil, i18n.Err("app.local_file_missing")
	}
	if !localmedia.IsAllowedExtension(track.Path) {
		return nil, localmedia.ErrUnsupportedFormat
	}
	settings, err := loadSettings()
	if err != nil {
		return nil, err
	}
	mode.Video = false
	dir, err := config.NewRuntimeDir()
	if err != nil {
		return nil, err
	}
	args := localPlaybackLaunchArgs(settings, mode, syncRoom)
	session, err := player.Start(ctx, filepath.Join(dir, "mpv.sock"), args...)
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	p := &Playback{player.New(session), session, dir}
	if err := p.player.Volume(ctx, volume); err != nil {
		p.Close()
		return nil, err
	}
	if err := p.player.Load(ctx, track.Path); err != nil {
		p.Close()
		return nil, i18n.Errorf("app.local_playback_start", err)
	}
	return p, nil
}

func localPlaybackLaunchArgs(settings config.Settings, mode PlaybackMode, syncRoom bool) []string {
	args := playerArgs(settings)
	args = append(args,
		"--no-config",
		"--ytdl=no",
		"--load-unsafe-playlists=no",
	)
	if mode.Paused || syncRoom {
		args = append(args, "--pause")
	}
	if syncRoom {
		args = append(args, "--keep-open=yes")
	}
	if mode.Position > 0 {
		args = append(args, "--start="+strconv.FormatFloat(mode.Position, 'f', 3, 64))
	}
	return args
}

func startPlaybackSource(ctx context.Context, source string, volume int, mode PlaybackMode, syncRoom, external bool, settings config.Settings) (*Playback, error) {
	dir, err := config.NewRuntimeDir()
	if err != nil {
		return nil, err
	}
	args, err := playbackLaunchArgs(settings, mode, syncRoom, external, dir)
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	start := player.Start
	if mode.Video {
		start = player.StartVideo
	}
	session, err := start(ctx, filepath.Join(dir, "mpv.sock"), args...)
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	p := &Playback{player.New(session), session, dir}
	if err := p.player.Volume(ctx, volume); err != nil {
		p.Close()
		return nil, err
	}
	if err := p.player.Load(ctx, source); err != nil {
		p.Close()
		return nil, i18n.Errorf("app.playback_start", err)
	}
	return p, nil
}

func playbackLaunchArgs(settings config.Settings, mode PlaybackMode, syncRoom, external bool, dir string) ([]string, error) {
	args := playerArgs(settings)
	args = append(args, "--load-unsafe-playlists=no")
	if external {
		// Try yt-dlp first and let mpv open the original HTTP URL for direct streams.
		args = append(args, "--ytdl=yes", "--script-opts-append=ytdl_hook-try_ytdl_first=yes",
			"--ytdl-raw-options=no-playlist=,ignore-config=")
	}
	if mode.Video && !external {
		// Prefer seekable HTTP tracks. Some videos only offer HLS.
		args = append([]string{"--ytdl-format=bv*[protocol=https]+ba[protocol=https]/b[protocol=https]/bv*+ba/b"}, args...)
	}
	if mode.Paused || syncRoom {
		args = append(args, "--pause")
	}
	if syncRoom {
		args = append(args, "--keep-open=yes")
		if mode.Video {
			controlArgs, err := player.RoomControlArgs(dir)
			if err != nil {
				return nil, i18n.Errorf("app.mpv_room_shortcuts", err)
			}
			args = append(args, controlArgs...)
		}
	}
	if mode.Position > 0 {
		args = append(args, "--start="+strconv.FormatFloat(mode.Position, 'f', 3, 64))
	}
	return args, nil
}

// Wait waits for playback to finish.
func (p *Playback) Wait(ctx context.Context) error { return p.session.Wait(ctx) }

// Close shuts down the player and removes its temporary socket directory.
func (p *Playback) Close() {
	p.session.Close()
	_ = os.RemoveAll(p.dir)
}

// Position returns the current playback position in seconds.
func (p *Playback) Position(ctx context.Context) (float64, error) { return p.player.Position(ctx) }

// Pause sets whether playback is paused.
func (p *Playback) Pause(ctx context.Context, paused bool) error {
	return p.player.SetPaused(ctx, paused)
}

// Seek changes the playback position by seconds.
func (p *Playback) Seek(ctx context.Context, seconds int) error {
	return p.player.Seek(ctx, seconds)
}

// SeekTo moves playback to an absolute position in seconds.
func (p *Playback) SeekTo(ctx context.Context, seconds float64) error {
	return p.player.SeekTo(ctx, seconds)
}

// WaitReady waits until mpv has loaded the media and can report its position.
func (p *Playback) WaitReady(ctx context.Context, video bool) error {
	waitCtx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	ticker := time.NewTicker(40 * time.Millisecond)
	defer ticker.Stop()
	for {
		if _, err := p.Position(waitCtx); err == nil {
			if !video {
				return nil
			}
			seekable, sErr := p.player.IsSeekable(waitCtx)
			dur, dErr := p.player.Duration(waitCtx)
			if (sErr == nil && seekable) || (dErr == nil && dur > 0) {
				return nil
			}
		}
		select {
		case <-waitCtx.Done():
			return waitCtx.Err()
		case <-ticker.C:
		}
	}
}

// Volume sets the playback volume.
func (p *Playback) Volume(ctx context.Context, volume int) error {
	return p.player.Volume(ctx, volume)
}

// PlaylistResults returns an ordered playlist in the same form as search results.
func (s *Service) PlaylistResults(ctx context.Context, name string) ([]youtube.Result, error) {
	db, err := openLibrary(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	tracks, err := db.PlaylistTracks(ctx, name)
	if err != nil {
		return nil, err
	}
	return resultsFromTracks(tracks), nil
}

// LibraryResults returns all downloaded tracks.
func (s *Service) LibraryResults(ctx context.Context) ([]youtube.Result, error) {
	db, err := openLibrary(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	tracks, err := db.DownloadedTracks(ctx)
	if err != nil {
		return nil, err
	}
	return resultsFromTracks(tracks), nil
}

func resultsFromTracks(tracks []library.Track) []youtube.Result {
	results := make([]youtube.Result, 0, len(tracks))
	for _, track := range tracks {
		watchURL := youtube.WatchURL(track.ID)
		if track.Source == "local" || localmedia.IsLocalID(track.ID) {
			watchURL = ""
		}
		results = append(results, youtube.Result{
			ID: track.ID, Title: track.Title, Artist: track.Artist,
			Duration: track.Duration, Thumbnail: track.Thumbnail, URL: watchURL,
		})
	}
	return results
}

func playerArgs(settings config.Settings) []string {
	args := slices.Clone(settings.Player.ExtraArgs)
	var filter string
	switch settings.Player.Equalizer {
	case "bass":
		filter = "bass=f=100:g=5"
	case "vocal":
		filter = "equalizer=f=2300:t=q:w=1:g=4"
	case "treble":
		filter = "treble=f=3500:g=5"
	}
	if filter != "" {
		args = append(args, "--af-add=lavfi=["+filter+"]")
	}
	return args
}
