package bridge

import (
	"context"
	"errors"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/kaset-player/kaset/internal/core/app"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/localmedia"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

// DownloadStatus represents the lifecycle state of a queued download job in the GUI.
type DownloadStatus string

const (
	DownloadQueued  DownloadStatus = "queued"
	DownloadRunning DownloadStatus = "running"
	DownloadDone    DownloadStatus = "done"
	DownloadFailed  DownloadStatus = "failed"
)

// DownloadJob describes one track download tracked by Controller.
type DownloadJob struct {
	ID       string
	Title    string
	Artist   string
	Status   DownloadStatus
	Progress string
	Path     string
	Err      string
}

// PlaybackSnapshot describes the unified playback bar and queue state pushed to UI subscribers.
type PlaybackSnapshot struct {
	Current      youtube.Result
	Queue        []youtube.Result
	QueueCursor  int
	Shuffled     bool
	RepeatMode   int
	Playing      bool
	Paused       bool
	ShowVideo    bool
	Position     float64
	Duration     float64
	Volume       int
	InRoom       bool
	RoomName     string
	RoomCanPlay  bool
	RoomCanQueue bool
	RoomCanNext  bool
	RoomCanPrev  bool
	StatusText   string
}

// RoomHooks lets an active Room session take over transport controls and MPRIS while connected.
type RoomHooks struct {
	Control   func(action string, position *float64)
	SetVolume func(volume int)
	SetVideo  func(video bool)
	QueueAdd  func(tracks []youtube.Result, after *string)
}

// Controller manages real playback (MPVPlayer / FakePlayer), personal queue, video handoff,
// background downloads, lyrics loading, and D-Bus MPRIS synchronization off the UI thread.
type Controller struct {
	br *Bridge

	mu            sync.Mutex
	queue         app.PlaybackQueue
	current       youtube.Result
	details       youtube.Result
	playing       *app.Playback
	playCancel    context.CancelFunc
	handoffCancel context.CancelFunc
	playSeq       int
	playID        int
	handoffID     int
	playFailures  int
	paused        bool
	showVideo     bool
	shuffled      bool
	repeatMode    int
	position      float64
	volume        int
	statusText    string
	maxDownloads  int

	inRoom     bool
	roomName   string
	roomState  app.RoomState
	roomHooks  *RoomHooks
	roomDetail youtube.Result

	jobs      []DownloadJob
	downloads []func([]DownloadJob)
	listeners []func(PlaybackSnapshot)
	lyricsSub []func(trackID, text string)
	badgeSub  []func()

	mediaCh chan app.MediaState
}

// NewController starts the playback/MPRIS/download coordinator over br.
func NewController(br *Bridge) *Controller {
	vol := 70
	maxDL := 2
	if br != nil && br.Service() != nil {
		if prefs, err := br.Service().Preferences(); err == nil {
			if prefs.Volume > 0 {
				vol = prefs.Volume
			}
			if prefs.MaxDownloads > 0 {
				maxDL = prefs.MaxDownloads
			}
		}
	}
	c := &Controller{
		br:           br,
		volume:       vol,
		maxDownloads: maxDL,
		mediaCh:      make(chan app.MediaState, 1),
	}
	if br != nil && br.Service() != nil {
		br.Go(func(ctx context.Context) {
			_ = br.Service().RunMedia(ctx, c.mediaCh, c.handleMediaAction)
		})
		br.Go(c.pollPositionLoop)
	}
	return c
}

// Subscribe registers fn for playback and queue state changes on the UI thread.
func (c *Controller) Subscribe(fn func(PlaybackSnapshot)) {
	if fn == nil {
		return
	}
	c.mu.Lock()
	c.listeners = append(c.listeners, fn)
	snap := c.snapshotLocked()
	c.mu.Unlock()
	c.br.UI(func() { fn(snap) })
}

// SubscribeDownloads registers fn for download job list updates on the UI thread.
func (c *Controller) SubscribeDownloads(fn func([]DownloadJob)) {
	if fn == nil {
		return
	}
	c.mu.Lock()
	c.downloads = append(c.downloads, fn)
	jobs := slices.Clone(c.jobs)
	c.mu.Unlock()
	c.br.UI(func() { fn(jobs) })
}

// SubscribeLyrics registers fn for sidecar lyrics updates whenever the active track changes.
func (c *Controller) SubscribeLyrics(fn func(trackID, text string)) {
	if fn == nil {
		return
	}
	c.mu.Lock()
	c.lyricsSub = append(c.lyricsSub, fn)
	id := c.activeTrackIDLocked()
	c.mu.Unlock()
	if id != "" {
		c.refreshLyrics(id)
	} else {
		c.br.UI(func() { fn("", "") })
	}
}

// SubscribeBadges registers fn to be notified when downloads or local scans alter track badges.
func (c *Controller) SubscribeBadges(fn func()) {
	if fn == nil {
		return
	}
	c.mu.Lock()
	c.badgeSub = append(c.badgeSub, fn)
	c.mu.Unlock()
}

// NotifyBadgesChanged triggers all badge subscribers on the UI thread.
func (c *Controller) NotifyBadgesChanged() {
	c.mu.Lock()
	subs := slices.Clone(c.badgeSub)
	c.mu.Unlock()
	c.br.UI(func() {
		for _, fn := range subs {
			fn()
		}
	})
}

// Snapshot returns the current playback snapshot.
func (c *Controller) Snapshot() PlaybackSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.snapshotLocked()
}

func (c *Controller) activeTrackIDLocked() string {
	if c.inRoom {
		return c.roomState.Video
	}
	return c.current.ID
}

func (c *Controller) snapshotLocked() PlaybackSnapshot {
	items, cursor := c.queue.Items()
	if c.inRoom {
		st := c.roomState
		canPlay := (st.Owner || st.CanControl) && st.Video != ""
		canQueue := st.QueueSupported && (st.Owner || st.CanAppend)
		title := st.Title
		if title == "" {
			title = c.roomDetail.Title
		}
		if title == "" {
			title = st.Video
		}
		artist := st.Artist
		if artist == "" {
			artist = c.roomDetail.Artist
		}
		dur := st.Duration
		if dur <= 0 {
			dur = c.roomDetail.Duration
		}
		return PlaybackSnapshot{
			Current: youtube.Result{
				ID:       st.Video,
				Title:    title,
				Artist:   artist,
				Duration: dur,
			},
			Queue:        slices.Clone(items),
			QueueCursor:  cursor,
			Playing:      st.Video != "" && !st.Stopped,
			Paused:       st.Paused,
			ShowVideo:    c.showVideo,
			Position:     st.Position,
			Duration:     dur,
			Volume:       c.volume,
			InRoom:       true,
			RoomName:     c.roomName,
			RoomCanPlay:  canPlay,
			RoomCanQueue: canQueue,
			RoomCanNext:  canPlay && st.QueueSupported && len(st.Queue) > 0,
			RoomCanPrev:  canPlay && st.QueueSupported && st.HasPrevious,
			StatusText:   c.statusText,
		}
	}
	return PlaybackSnapshot{
		Current:     c.current,
		Queue:       slices.Clone(items),
		QueueCursor: cursor,
		Shuffled:    c.shuffled,
		RepeatMode:  c.repeatMode,
		Playing:     c.playing != nil,
		Paused:      c.paused,
		ShowVideo:   c.showVideo,
		Position:    c.position,
		Duration:    c.current.Duration,
		Volume:      c.volume,
		StatusText:  c.statusText,
	}
}

func (c *Controller) broadcast() {
	c.mu.Lock()
	snap := c.snapshotLocked()
	subs := slices.Clone(c.listeners)
	media := c.mediaStateLocked()
	c.mu.Unlock()

	select {
	case <-c.mediaCh:
	default:
	}
	c.mediaCh <- media

	c.br.UI(func() {
		for _, fn := range subs {
			fn(snap)
		}
	})
}

func (c *Controller) mediaStateLocked() app.MediaState {
	if c.inRoom {
		st := c.roomState
		info := c.roomDetail
		status := "Stopped"
		if st.Video != "" && !st.Stopped {
			status = "Playing"
			if st.Paused {
				status = "Paused"
			}
		}
		canControl := st.Owner || st.CanControl
		title := st.Title
		if title == "" {
			title = info.Title
		}
		if title == "" {
			title = st.Video
		}
		artist, album := st.Artist, st.Album
		if artist == "" {
			artist = info.Artist
		}
		if album == "" {
			album = info.Album
		}
		return app.MediaState{
			ID: st.Video, Title: title, Artist: artist, Album: album, Artwork: info.Thumbnail,
			Status: status, Position: st.Position, Duration: st.Duration, Volume: c.volume,
			CanPlay:     canControl && st.Video != "",
			CanSeek:     canControl && st.Video != "",
			CanNext:     canControl && len(st.Queue) > 0,
			CanPrevious: canControl && st.HasPrevious,
		}
	}
	status := "Stopped"
	if c.playing != nil {
		status = "Playing"
		if c.paused {
			status = "Paused"
		}
	}
	items, cursor := c.queue.Items()
	hasQueue := len(items) > 0
	album := c.current.Album
	if album == "" && c.details.ID == c.current.ID {
		album = c.details.Album
	}
	artwork := c.current.Thumbnail
	if artwork == "" && c.details.ID == c.current.ID {
		artwork = c.details.Thumbnail
	}
	return app.MediaState{
		ID: c.current.ID, Title: c.current.Title, Artist: c.current.Artist,
		Album: album, Artwork: artwork,
		Status: status, Position: c.position, Duration: c.current.Duration, Volume: c.volume,
		CanPlay:     hasQueue,
		CanSeek:     c.playing != nil,
		CanNext:     hasQueue && (c.repeatMode == 2 || cursor+1 < len(items)),
		CanPrevious: hasQueue && (c.repeatMode == 2 || cursor > 0),
	}
}

// StopAll halts active local playback cleanly on shutdown or before joining a room.
func (c *Controller) StopAll() {
	c.mu.Lock()
	c.cancelHandoffLocked()
	if c.playCancel != nil {
		c.playCancel()
		c.playCancel = nil
	}
	c.playSeq++
	c.playID = c.playSeq
	c.playing = nil
	c.current = youtube.Result{}
	c.position = 0
	c.paused = false
	c.mu.Unlock()
	c.broadcast()
}

// PlayList replaces the personal queue with tracks starting at index startIdx and begins playback.
func (c *Controller) PlayList(tracks []youtube.Result, startIdx int) {
	if len(tracks) == 0 {
		return
	}
	if startIdx < 0 || startIdx >= len(tracks) {
		startIdx = 0
	}
	c.mu.Lock()
	if c.inRoom {
		c.statusText = i18n.T("tui.room_local_blocked")
		c.mu.Unlock()
		c.broadcast()
		return
	}
	c.queue.Replace(slices.Clone(tracks), startIdx)
	c.shuffled = false
	c.playFailures = 0
	target, ok := c.queue.Current()
	c.mu.Unlock()
	if ok {
		c.startTrackAt(target, 0, false)
	}
}

// PlayShuffled replaces the personal queue with tracks, enables shuffle, and plays immediately.
func (c *Controller) PlayShuffled(tracks []youtube.Result) {
	if len(tracks) == 0 {
		return
	}
	c.mu.Lock()
	if c.inRoom {
		c.statusText = i18n.T("tui.room_local_blocked")
		c.mu.Unlock()
		c.broadcast()
		return
	}
	c.queue.Replace(slices.Clone(tracks), 0)
	c.shuffled = c.queue.ToggleShuffle()
	c.playFailures = 0
	target, ok := c.queue.Current()
	c.mu.Unlock()
	if ok {
		c.startTrackAt(target, 0, false)
	}
}

// AppendToQueue appends track to the personal queue (or active room queue if connected and permitted),
// starting playback automatically when idle outside a room.
func (c *Controller) AppendToQueue(track youtube.Result) {
	c.mu.Lock()
	if c.inRoom {
		hooks := c.roomHooks
		c.mu.Unlock()
		if hooks != nil && hooks.QueueAdd != nil {
			hooks.QueueAdd([]youtube.Result{track}, nil)
		}
		return
	}
	items, cursor := c.queue.Items()
	wasEmpty := len(items) == 0
	items = append(slices.Clone(items), track)
	if wasEmpty {
		cursor = 0
	}
	c.queue.Replace(items, cursor)
	idle := c.playing == nil && c.current.ID == ""
	c.mu.Unlock()
	if idle {
		c.startTrackAt(track, 0, false)
	} else {
		c.broadcast()
	}
}

// SelectQueueIndex jumps to idx in the personal queue and plays it.
func (c *Controller) SelectQueueIndex(idx int) {
	c.mu.Lock()
	if c.inRoom {
		c.mu.Unlock()
		return
	}
	items, _ := c.queue.Items()
	if idx < 0 || idx >= len(items) {
		c.mu.Unlock()
		return
	}
	c.queue.Replace(items, idx)
	c.playFailures = 0
	target := items[idx]
	c.mu.Unlock()
	c.startTrackAt(target, 0, false)
}

// RemoveQueueIndex removes idx from the personal queue.
func (c *Controller) RemoveQueueIndex(idx int) {
	c.mu.Lock()
	if c.inRoom {
		c.mu.Unlock()
		return
	}
	items, cursor := c.queue.Items()
	if idx < 0 || idx >= len(items) {
		c.mu.Unlock()
		return
	}
	removedActive := idx == cursor
	items = slices.Delete(slices.Clone(items), idx, idx+1)
	if len(items) == 0 {
		c.queue.Replace(nil, 0)
		c.mu.Unlock()
		c.StopAll()
		return
	}
	if idx < cursor || cursor >= len(items) {
		cursor = max(0, cursor-1)
	}
	c.queue.Replace(items, cursor)
	next := items[cursor]
	c.mu.Unlock()
	if removedActive {
		c.startTrackAt(next, 0, false)
	} else {
		c.broadcast()
	}
}

// ClearQueue empties the personal queue and stops local playback.
func (c *Controller) ClearQueue() {
	c.mu.Lock()
	if c.inRoom {
		c.mu.Unlock()
		return
	}
	c.queue.Replace(nil, 0)
	c.mu.Unlock()
	c.StopAll()
}

// ToggleShuffle toggles shuffle on the personal queue.
func (c *Controller) ToggleShuffle() {
	c.mu.Lock()
	if c.inRoom {
		c.mu.Unlock()
		return
	}
	c.shuffled = c.queue.ToggleShuffle()
	c.mu.Unlock()
	c.broadcast()
}

// CycleRepeat cycles repeat mode on the personal queue (0=off, 1=one, 2=all).
func (c *Controller) CycleRepeat() {
	c.mu.Lock()
	if c.inRoom {
		c.mu.Unlock()
		return
	}
	c.repeatMode = int(c.queue.CycleRepeat())
	c.mu.Unlock()
	c.broadcast()
}

// SeekBy shifts playback position by deltaSeconds relative to the current position.
func (c *Controller) SeekBy(deltaSeconds float64) {
	c.mu.Lock()
	pos := c.position
	if c.inRoom {
		pos = c.roomState.Position
	}
	c.mu.Unlock()
	c.SeekTo(math.Max(0, pos+deltaSeconds))
}

// AdjustVolume shifts volume by delta percentage points clamped to [0, 100].
func (c *Controller) AdjustVolume(delta int) {
	c.mu.Lock()
	next := min(100, max(0, c.volume+delta))
	c.mu.Unlock()
	c.SetVolume(next)
}

// SetMaxDownloads updates the concurrency limit for queued background downloads.
func (c *Controller) SetMaxDownloads(n int) {
	if n < 1 {
		n = 1
	}
	c.mu.Lock()
	c.maxDownloads = n
	c.mu.Unlock()
}

// TogglePlayPause toggles play/pause on the active session or room.
func (c *Controller) TogglePlayPause() {
	c.mu.Lock()
	if c.inRoom {
		hooks := c.roomHooks
		paused := c.roomState.Paused
		c.mu.Unlock()
		if hooks != nil && hooks.Control != nil {
			action := "pause"
			if paused {
				action = "play"
			}
			hooks.Control(action, nil)
		}
		return
	}
	p := c.playing
	if p == nil {
		if target, ok := c.queue.Current(); ok {
			c.mu.Unlock()
			c.startTrackAt(target, 0, false)
			return
		}
		c.mu.Unlock()
		return
	}
	nextPaused := !c.paused
	c.paused = nextPaused
	c.mu.Unlock()
	c.broadcast()
	c.br.Go(func(ctx context.Context) {
		req, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		_ = p.Pause(req, nextPaused)
	})
}

// Next advances to the next track in the personal queue or active room.
func (c *Controller) Next() {
	c.mu.Lock()
	if c.inRoom {
		hooks := c.roomHooks
		c.mu.Unlock()
		if hooks != nil && hooks.Control != nil {
			hooks.Control("next", nil)
		}
		return
	}
	track, ok := c.queue.Move(1, false)
	if ok {
		c.playFailures = 0
	}
	c.mu.Unlock()
	if ok {
		c.startTrackAt(track, 0, false)
	}
}

// Previous moves to the previous track in the personal queue or active room.
func (c *Controller) Previous() {
	c.mu.Lock()
	if c.inRoom {
		hooks := c.roomHooks
		c.mu.Unlock()
		if hooks != nil && hooks.Control != nil {
			hooks.Control("previous", nil)
		}
		return
	}
	track, ok := c.queue.Move(-1, false)
	if ok {
		c.playFailures = 0
	}
	c.mu.Unlock()
	if ok {
		c.startTrackAt(track, 0, false)
	}
}

// SeekTo jumps to an absolute playback position in seconds.
func (c *Controller) SeekTo(seconds float64) {
	seconds = math.Max(0, seconds)
	c.mu.Lock()
	if c.inRoom {
		hooks := c.roomHooks
		c.mu.Unlock()
		if hooks != nil && hooks.Control != nil {
			pos := seconds
			hooks.Control("seek", &pos)
		}
		return
	}
	p := c.playing
	if p == nil {
		c.mu.Unlock()
		return
	}
	c.position = seconds
	c.mu.Unlock()
	c.broadcast()
	c.br.Go(func(ctx context.Context) {
		req, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		_ = p.SeekTo(req, seconds)
	})
}

// SetVolume updates local playback volume (0..100).
func (c *Controller) SetVolume(vol int) {
	vol = min(100, max(0, vol))
	c.mu.Lock()
	c.volume = vol
	if c.inRoom {
		hooks := c.roomHooks
		c.mu.Unlock()
		if hooks != nil && hooks.SetVolume != nil {
			hooks.SetVolume(vol)
		}
		c.broadcast()
		return
	}
	p := c.playing
	c.mu.Unlock()
	c.broadcast()
	if p != nil {
		c.br.Go(func(ctx context.Context) {
			req, cancel := context.WithTimeout(ctx, time.Second)
			defer cancel()
			_ = p.Volume(req, vol)
		})
	}
}

// ToggleVideo switches between audio-only and the external mpv video window with seamless handoff.
func (c *Controller) ToggleVideo() {
	c.mu.Lock()
	c.showVideo = !c.showVideo
	show := c.showVideo
	if c.inRoom {
		hooks := c.roomHooks
		c.mu.Unlock()
		if hooks != nil && hooks.SetVideo != nil {
			hooks.SetVideo(show)
		}
		c.broadcast()
		return
	}
	cur := c.current
	p := c.playing
	pos := c.position
	paused := c.paused
	c.mu.Unlock()
	c.broadcast()

	if cur.ID == "" || localmedia.IsLocalID(cur.ID) {
		return
	}
	if p != nil {
		c.handoffVideo(cur)
		return
	}
	c.startTrackAt(cur, pos, paused)
}

func (c *Controller) cancelHandoffLocked() {
	c.handoffID++
	if c.handoffCancel != nil {
		c.handoffCancel()
		c.handoffCancel = nil
	}
}

func (c *Controller) startTrackAt(track youtube.Result, position float64, paused bool) {
	c.mu.Lock()
	c.cancelHandoffLocked()
	if c.playCancel != nil {
		c.playCancel()
	}
	ctx, cancel := context.WithCancel(c.br.Context())
	c.playCancel = cancel
	c.playSeq++
	c.playID = c.playSeq
	id := c.playID
	vol := c.volume
	showVideo := c.showVideo && !localmedia.IsLocalID(track.ID)
	c.current = track
	c.details = youtube.Result{}
	c.playing = nil
	c.paused = paused
	c.position = position
	c.statusText = i18n.T("tui.playback_starting")
	c.mu.Unlock()
	c.broadcast()
	c.refreshLyrics(track.ID)
	c.fetchTrackDetails(ctx, track.ID, id, false)

	c.br.Go(func(_ context.Context) {
		defer cancel()
		mode := app.PlaybackMode{Video: showVideo, Position: position, Paused: paused}
		p, err := c.br.Service().StartPlaybackAt(ctx, track.ID, vol, mode)
		if err != nil {
			c.handlePlaybackEnded(id, err)
			return
		}
		defer p.Close()

		c.mu.Lock()
		if c.playID != id {
			c.mu.Unlock()
			return
		}
		c.playing = p
		c.statusText = ""
		curVol := c.volume
		curPaused := c.paused
		c.mu.Unlock()
		c.broadcast()

		req, stop := context.WithTimeout(ctx, time.Second)
		_ = p.Volume(req, curVol)
		_ = p.Pause(req, curPaused)
		stop()

		waitErr := p.Wait(ctx)
		c.handlePlaybackEnded(id, waitErr)
	})
}

func (c *Controller) handoffVideo(track youtube.Result) {
	c.mu.Lock()
	c.cancelHandoffLocked()
	ctx, cancel := context.WithCancel(c.br.Context())
	c.handoffCancel = cancel
	c.playSeq++
	handoffID := c.handoffID
	oldPlayID := c.playID
	newPlayID := c.playSeq
	oldPlaying := c.playing
	targetVideo := c.showVideo
	startPos := c.position
	vol := c.volume
	paused := c.paused
	if targetVideo {
		c.statusText = i18n.T("tui.video_preparing")
	} else {
		c.statusText = i18n.T("tui.audio_switching")
	}
	c.mu.Unlock()
	c.broadcast()

	c.br.Go(func(_ context.Context) {
		defer cancel()
		mode := app.PlaybackMode{Video: targetVideo, Position: startPos, Paused: true}
		p, err := c.br.Service().StartPlaybackAt(ctx, track.ID, vol, mode)
		if err != nil {
			c.onHandoffFailed(handoffID)
			return
		}
		defer p.Close()
		if err := p.WaitReady(ctx, targetVideo); err != nil {
			c.onHandoffFailed(handoffID)
			return
		}
		pos := startPos
		if oldPlaying != nil {
			posCtx, posStop := context.WithTimeout(ctx, 300*time.Millisecond)
			if cur, err := oldPlaying.Position(posCtx); err == nil && cur >= 0 {
				pos = cur
			}
			posStop()
		}
		_ = p.SeekTo(ctx, pos)
		_ = p.Volume(ctx, vol)
		if !paused {
			_ = p.Pause(ctx, false)
		}

		c.mu.Lock()
		if c.handoffID != handoffID || c.playID != oldPlayID {
			c.mu.Unlock()
			return
		}
		oldCancel := c.playCancel
		c.handoffCancel = nil
		c.playCancel = cancel
		c.playID = newPlayID
		c.playing = p
		c.position = pos
		c.statusText = ""
		curVol := c.volume
		curPaused := c.paused
		c.mu.Unlock()
		if oldCancel != nil {
			oldCancel()
		}
		c.broadcast()

		req, stop := context.WithTimeout(ctx, time.Second)
		_ = p.Volume(req, curVol)
		_ = p.Pause(req, curPaused)
		stop()

		waitErr := p.Wait(ctx)
		c.handlePlaybackEnded(newPlayID, waitErr)
	})
}

func (c *Controller) onHandoffFailed(handoffID int) {
	c.mu.Lock()
	if c.handoffID == handoffID {
		c.handoffCancel = nil
		c.statusText = i18n.T("tui.video_handoff_failed")
	}
	c.mu.Unlock()
	c.broadcast()
}

func (c *Controller) handlePlaybackEnded(id int, err error) {
	c.mu.Lock()
	if c.playID != id {
		c.mu.Unlock()
		return
	}
	c.playing = nil
	c.current = youtube.Result{}
	c.position = 0
	if errors.Is(err, app.ErrMediaUnavailable) {
		c.playFailures++
		items, _ := c.queue.Items()
		if c.playFailures < len(items) {
			if next, ok := c.queue.Move(1, false); ok {
				c.mu.Unlock()
				c.startTrackAt(next, 0, false)
				return
			}
		}
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		c.statusText = err.Error()
		c.mu.Unlock()
		c.broadcast()
		return
	}
	if err == nil {
		if next, ok := c.queue.Move(1, true); ok {
			c.playFailures = 0
			c.mu.Unlock()
			c.startTrackAt(next, 0, false)
			return
		}
	}
	c.mu.Unlock()
	c.broadcast()
}

func (c *Controller) pollPositionLoop(ctx context.Context) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.mu.Lock()
			p := c.playing
			id := c.playID
			inRoom := c.inRoom
			c.mu.Unlock()
			if p == nil || inRoom {
				continue
			}
			req, cancel := context.WithTimeout(ctx, 350*time.Millisecond)
			st, err := p.RefreshState(req)
			cancel()
			if err != nil || !st.Loaded {
				continue
			}
			c.mu.Lock()
			changed := false
			if c.playID == id && c.playing == p {
				if math.Abs(c.position-st.Position) >= 0.2 {
					c.position = st.Position
					changed = true
				}
				if st.Duration > 0 && c.current.Duration <= 0 {
					c.current.Duration = st.Duration
					changed = true
				}
			}
			c.mu.Unlock()
			if changed {
				c.broadcast()
			}
		}
	}
}

func (c *Controller) fetchTrackDetails(ctx context.Context, trackID string, playID int, forRoom bool) {
	if trackID == "" || localmedia.IsLocalID(trackID) || c.br == nil || c.br.Service() == nil {
		return
	}
	c.br.Go(func(appCtx context.Context) {
		base := ctx
		if base == nil {
			base = appCtx
		}
		req, cancel := context.WithTimeout(base, 12*time.Second)
		defer cancel()
		info, err := c.br.Service().TrackDetails(req, trackID)
		if err != nil {
			return
		}
		c.mu.Lock()
		updated := false
		if forRoom {
			if c.inRoom && c.roomState.Video == trackID {
				c.roomDetail = info
				updated = true
			}
		} else if c.playID == playID && c.current.ID == trackID {
			c.details = info
			if c.current.Duration <= 0 && info.Duration > 0 {
				c.current.Duration = info.Duration
			}
			updated = true
		}
		c.mu.Unlock()
		if updated {
			c.broadcast()
		}
	})
}

func (c *Controller) refreshLyrics(trackID string) {
	c.mu.Lock()
	subs := slices.Clone(c.lyricsSub)
	c.mu.Unlock()
	if len(subs) == 0 {
		return
	}
	if trackID == "" || c.br == nil || c.br.Service() == nil {
		c.br.UI(func() {
			for _, fn := range subs {
				fn("", "")
			}
		})
		return
	}
	c.br.Go(func(ctx context.Context) {
		text, err := c.br.Service().Lyrics(ctx, trackID)
		if err != nil {
			text = ""
		}
		c.br.UI(func() {
			for _, fn := range subs {
				fn(trackID, text)
			}
		})
	})
}

func (c *Controller) handleMediaAction(action app.MediaAction) {
	c.mu.Lock()
	inRoom := c.inRoom
	hooks := c.roomHooks
	roomState := c.roomState
	curPos := c.position
	c.mu.Unlock()

	if inRoom {
		if action.Name == "volume" {
			c.SetVolume(int(action.Value*100 + 0.5))
			return
		}
		if !(roomState.Owner || roomState.CanControl) || hooks == nil || hooks.Control == nil {
			return
		}
		switch action.Name {
		case "play", "pause", "stop", "next", "previous":
			hooks.Control(action.Name, nil)
		case "toggle":
			act := "pause"
			if roomState.Paused {
				act = "play"
			}
			hooks.Control(act, nil)
		case "seek":
			target := math.Max(0, roomState.Position+action.Value)
			hooks.Control("seek", &target)
		}
		return
	}

	switch action.Name {
	case "next":
		c.Next()
	case "previous":
		c.Previous()
	case "stop":
		c.StopAll()
	case "play":
		c.mu.Lock()
		paused := c.paused
		playing := c.playing != nil
		c.mu.Unlock()
		if !playing || paused {
			c.TogglePlayPause()
		}
	case "pause":
		c.mu.Lock()
		paused := c.paused
		playing := c.playing != nil
		c.mu.Unlock()
		if playing && !paused {
			c.TogglePlayPause()
		}
	case "toggle":
		c.TogglePlayPause()
	case "seek":
		c.SeekTo(curPos + action.Value)
	case "volume":
		c.SetVolume(int(action.Value*100 + 0.5))
	}
}

// AttachRoom binds an active listening room session to the shared player bar and MPRIS endpoint.
func (c *Controller) AttachRoom(name string, hooks RoomHooks) {
	c.StopAll()
	c.mu.Lock()
	c.inRoom = true
	c.roomName = name
	c.roomState = app.RoomState{}
	c.roomDetail = youtube.Result{}
	c.roomHooks = &hooks
	c.mu.Unlock()
	c.broadcast()
}

// UpdateRoomState refreshes room playback metadata, MPRIS state, and lyrics when the room track changes.
func (c *Controller) UpdateRoomState(name string, state app.RoomState) {
	c.mu.Lock()
	if !c.inRoom {
		c.mu.Unlock()
		return
	}
	prevVideo := c.roomState.Video
	if name != "" {
		c.roomName = name
	}
	c.roomState = state
	if state.Video != prevVideo {
		c.roomDetail = youtube.Result{}
	}
	c.mu.Unlock()
	c.broadcast()
	if state.Video != prevVideo {
		c.refreshLyrics(state.Video)
		c.fetchTrackDetails(nil, state.Video, 0, true)
	}
}

// DetachRoom restores local personal-queue control after leaving a listening room.
func (c *Controller) DetachRoom() {
	c.mu.Lock()
	c.inRoom = false
	c.roomName = ""
	c.roomState = app.RoomState{}
	c.roomDetail = youtube.Result{}
	c.roomHooks = nil
	c.mu.Unlock()
	c.broadcast()
	c.refreshLyrics("")
}

// EnqueueDownload queues track for background download and streams DownloadEvent progress to subscribers.
func (c *Controller) EnqueueDownload(track youtube.Result) {
	if track.ID == "" || localmedia.IsLocalID(track.ID) {
		return
	}
	c.mu.Lock()
	for i, j := range c.jobs {
		if j.ID == track.ID {
			if j.Status == DownloadFailed {
				c.jobs[i].Status = DownloadQueued
				c.jobs[i].Err = ""
				c.jobs[i].Progress = ""
				c.mu.Unlock()
				c.broadcastDownloads()
				c.pumpDownloads()
				return
			}
			c.mu.Unlock()
			return
		}
	}
	title := track.Title
	if title == "" {
		title = track.ID
	}
	c.jobs = append(c.jobs, DownloadJob{
		ID:     track.ID,
		Title:  title,
		Artist: track.Artist,
		Status: DownloadQueued,
	})
	c.mu.Unlock()
	c.broadcastDownloads()
	c.pumpDownloads()
}

// EnqueueDownloads queues multiple tracks for background download.
func (c *Controller) EnqueueDownloads(tracks []youtube.Result) {
	for _, tr := range tracks {
		c.EnqueueDownload(tr)
	}
}

func (c *Controller) broadcastDownloads() {
	c.mu.Lock()
	jobs := slices.Clone(c.jobs)
	subs := slices.Clone(c.downloads)
	c.mu.Unlock()
	c.br.UI(func() {
		for _, fn := range subs {
			fn(jobs)
		}
	})
}

func (c *Controller) pumpDownloads() {
	if c.br == nil || c.br.Service() == nil {
		return
	}
	c.mu.Lock()
	running := 0
	for _, j := range c.jobs {
		if j.Status == DownloadRunning {
			running++
		}
	}
	var toStart []string
	for i := range c.jobs {
		if running >= c.maxDownloads {
			break
		}
		if c.jobs[i].Status == DownloadQueued {
			c.jobs[i].Status = DownloadRunning
			c.jobs[i].Progress = ""
			c.jobs[i].Err = ""
			running++
			toStart = append(toStart, c.jobs[i].ID)
		}
	}
	c.mu.Unlock()
	if len(toStart) == 0 {
		return
	}
	c.broadcastDownloads()

	for _, id := range toStart {
		trackID := id
		c.br.Go(func(ctx context.Context) {
			events := make(chan app.DownloadEvent, 16)
			done := make(chan struct{})
			go func() {
				defer close(done)
				for ev := range events {
					c.mu.Lock()
					for i := range c.jobs {
						if c.jobs[i].ID != trackID {
							continue
						}
						if ev.Done {
							if ev.Err != nil {
								c.jobs[i].Status = DownloadFailed
								c.jobs[i].Err = ev.Err.Error()
							} else {
								c.jobs[i].Status = DownloadDone
								c.jobs[i].Path = ev.Path
								c.jobs[i].Progress = "100%"
							}
						} else if ev.Progress != "" {
							c.jobs[i].Progress = ev.Progress
						}
						break
					}
					c.mu.Unlock()
					c.broadcastDownloads()
				}
			}()
			_, err := c.br.Service().DownloadEvents(ctx, trackID, "", events)
			close(events)
			<-done
			if err == nil {
				c.NotifyBadgesChanged()
			}
			c.pumpDownloads()
		})
	}
}
