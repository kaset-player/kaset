package app

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/kaset-player/kaset/internal/localmedia"
	"github.com/kaset-player/kaset/internal/room"
)

type pendingRoomPlayback struct {
	playback  *Playback
	finished  <-chan error
	showVideo bool
	deadline  time.Time
}

type roomPlayback struct {
	playback                         *Playback
	finished                         <-chan error
	pending                          *pendingRoomPlayback
	pendingFailedFor                 *bool
	video, previous                  string
	trackSequence, revision          uint64
	readySentSeq                     uint64
	lastGateOSD                      string
	deadline                         time.Time
	paused, failed, reportedDuration bool
	localMissing                     bool
	volume                           int
	showVideo, ready                 bool
	seekPendingUntil                 time.Time
	lastRoomSeek                     time.Time
	roomSeekPosition                 float64
}

func (p *roomPlayback) closePending() {
	if p.pending != nil {
		if p.pending.playback != nil {
			p.pending.playback.Close()
		}
		p.pending = nil
	}
}

func (p *roomPlayback) close() {
	p.closePending()
	p.pendingFailedFor = nil
	p.ready = false
	p.localMissing = false
	p.lastGateOSD = ""
	p.seekPendingUntil, p.lastRoomSeek = time.Time{}, time.Time{}
	if p.playback != nil {
		p.playback.Close()
		p.playback, p.finished = nil, nil
	}
}

func (p *roomPlayback) pause(ctx context.Context) error {
	if p.playback == nil {
		return nil
	}
	p.paused, p.revision = true, 0
	return p.playback.Pause(ctx, true)
}

func (p *roomPlayback) sync(ctx context.Context, s *Service, client *room.Client, cache *roomAudioCache, state RoomState, volume int, showVideo bool, status func(string)) error {
	transition := p.video != state.Video || p.trackSequence != state.TrackSequence
	if state.TrackSequence != 0 {
		p.previous = state.PreviousVideo
	} else if transition {
		p.previous = p.video
	}
	next := ""
	if len(state.Queue) != 0 {
		next = state.Queue[0].Video
	}
	cache.sync(ctx, state.Video, p.previous, next)
	if transition || (p.showVideo != showVideo && (p.playback == nil || !p.ready || p.failed)) {
		p.close()
		p.showVideo = showVideo
		p.video, p.trackSequence = state.Video, state.TrackSequence
		p.revision, p.paused, p.reportedDuration = 0, true, false
		if state.Local != nil {
			match, matchErr := s.ResolveRoomLocalTrack(ctx, state.Local)
			if matchErr != nil || match.Kind == localmedia.MatchNone || !match.Approved {
				p.localMissing = true
				p.ready = true
				if matchErr == nil && match.Kind == localmedia.MatchProbable && !match.Approved {
					status("Olası yerel eşleşme (onay gerekli): " + match.CandidateTitle)
				} else {
					status("Dosya yok: " + state.Title)
				}
				if shouldSendReady(state, p.readySentSeq) {
					if _, rErr := client.Ready(ctx, state.TrackSequence); rErr == nil {
						p.readySentSeq = state.TrackSequence
					}
				}
				return nil
			}
			playback, err := s.startLocalPlayback(ctx, match.TrackID, volume, PlaybackMode{Position: state.Position}, true)
			if err != nil {
				p.localMissing = true
				p.ready = true
				status("Dosya yok: " + state.Title)
				if shouldSendReady(state, p.readySentSeq) {
					if _, rErr := client.Ready(ctx, state.TrackSequence); rErr == nil {
						p.readySentSeq = state.TrackSequence
					}
				}
				return nil
			}
			p.failed, p.volume, p.playback = false, volume, playback
			result := make(chan error, 1)
			go func() { result <- playback.Wait(ctx) }()
			p.finished = result
			p.deadline = time.Now().Add(35 * time.Second)
			status("Yerel parça: " + state.Title)
		} else {
			playback, err := startRoomSource(ctx, s, cache, state, volume, showVideo)
			if err != nil {
				return err
			}
			if p.failed {
				status("")
			}
			p.failed, p.volume, p.playback = false, volume, playback
			result := make(chan error, 1)
			go func() { result <- playback.Wait(ctx) }()
			p.finished = result
			p.deadline = time.Now().Add(35 * time.Second)
			status("Parça: " + p.video)
		}
	} else if p.localMissing {
		if shouldSendReady(state, p.readySentSeq) {
			if _, rErr := client.Ready(ctx, state.TrackSequence); rErr == nil {
				p.readySentSeq = state.TrackSequence
			}
		}
		return nil
	} else if p.showVideo != showVideo {
		p.syncPendingMode(ctx, s, cache, state, volume, showVideo, status)
	} else {
		p.closePending()
		p.pendingFailedFor = nil
	}
	if p.failed {
		return nil
	}
	select {
	case err := <-p.finished:
		p.finished = nil
		if err != nil {
			return err
		}
	default:
	}

	if volume != p.volume {
		if err := p.playback.Volume(ctx, volume); err != nil {
			return err
		}
		p.volume = volume
	}
	position, err := p.playback.Position(ctx)
	if err != nil {
		if time.Now().After(p.deadline) {
			return err
		}
		return nil
	}
	if !p.ready {
		if showVideo {
			seekable, sErr := p.playback.player.IsSeekable(ctx)
			dur, dErr := p.playback.player.Duration(ctx)
			if (sErr != nil && dErr != nil) || (sErr == nil && !seekable && (dErr != nil || dur <= 0)) {
				if time.Now().After(p.deadline) {
					return fmt.Errorf("video akışı hazırlanamadı")
				}
				return nil
			}
		}
		select {
		case <-p.playback.session.Seeks():
		default:
		}
	}
	p.ready = true
	p.deadline = time.Now().Add(35 * time.Second)
	if shouldSendReady(state, p.readySentSeq) {
		if updated, err := client.Ready(ctx, state.TrackSequence); err == nil {
			p.readySentSeq = state.TrackSequence
			if updated.Revision >= state.Revision {
				state = updated
			}
		}
	}
	if state.QueueSupported && state.Owner && state.Duration == 0 && !p.reportedDuration {
		duration, err := p.playback.player.Duration(ctx)
		if err == nil && duration > 0 {
			_, err = client.Control(ctx, room.Command{Action: "duration", Video: p.video, Position: &duration})
			p.reportedDuration = err == nil
		}
	}
	target := state.Position
	threshold := 1.25
	if p.revision != state.Revision && (p.revision != 0 || target >= 1.25) {
		threshold = 0.25
	}
	moved := math.Abs(position-target) > threshold
	if moved {
		p.roomSeekPosition, p.lastRoomSeek = target, time.Now()
		if err := p.playback.player.SeekTo(ctx, target); err != nil {
			return err
		}
	}
	waiting := playbackWaiting(state)
	if p.paused != waiting || moved || p.revision != state.Revision {
		if err := p.playback.Pause(ctx, waiting); err != nil {
			return err
		}
	}
	if state.Gate != nil && showVideo {
		text := gateStatusText(state.Gate)
		if text != p.lastGateOSD {
			_ = p.playback.player.ShowText(ctx, text, 2*time.Second)
			p.lastGateOSD = text
		}
	} else {
		p.lastGateOSD = ""
	}
	p.paused, p.revision = waiting, state.Revision
	return nil
}

func shouldSendReady(state RoomState, sentSeq uint64) bool {
	return state.ReadyGate && state.TrackSequence != 0 && sentSeq != state.TrackSequence
}

func playbackWaiting(state RoomState) bool {
	return state.Paused || state.StartsIn > 0 || state.Gate != nil
}

func gateStatusText(gate *room.Gate) string {
	return fmt.Sprintf("Başlamak için bekleniyor · %d/%d hazır · %d sn", gate.Ready, gate.Total, int(math.Ceil(gate.ExpiresIn)))
}

func startRoomSource(ctx context.Context, s *Service, cache *roomAudioCache, state RoomState, volume int, showVideo bool) (*Playback, error) {
	mode := PlaybackMode{Video: showVideo, Position: state.Position}
	if state.Source != "" {
		settings, err := loadSettings()
		if err != nil {
			return nil, err
		}
		return startPlaybackSource(ctx, state.Source, volume, mode, true, true, settings)
	}
	return s.startPlayback(ctx, state.Video, volume, mode, true, cache.path(state.Video))
}

func (p *roomPlayback) syncPendingMode(ctx context.Context, s *Service, cache *roomAudioCache, state RoomState, volume int, showVideo bool, status func(string)) {
	if p.pendingFailedFor != nil && *p.pendingFailedFor == showVideo {
		return
	}
	if p.pending == nil || p.pending.showVideo != showVideo {
		p.closePending()
		p.pendingFailedFor = nil
		nextPlayback, err := startRoomSource(ctx, s, cache, state, volume, showVideo)
		if err != nil {
			failed := showVideo
			p.pendingFailedFor = &failed
			status("Video geçişi başlatılamadı; mevcut oynatma sürüyor.")
			return
		}
		result := make(chan error, 1)
		go func() { result <- nextPlayback.Wait(ctx) }()
		p.pending = &pendingRoomPlayback{
			playback:  nextPlayback,
			finished:  result,
			showVideo: showVideo,
			deadline:  time.Now().Add(35 * time.Second),
		}
		return
	}

	select {
	case err := <-p.pending.finished:
		p.closePending()
		if err != nil {
			failed := showVideo
			p.pendingFailedFor = &failed
			status("Video geçişi açılamadı; mevcut oynatma sürüyor.")
		}
		return
	default:
	}

	if time.Now().After(p.pending.deadline) {
		p.closePending()
		failed := showVideo
		p.pendingFailedFor = &failed
		status("Video geçişi zaman aşımına uğradı; mevcut oynatma sürüyor.")
		return
	}

	if _, err := p.pending.playback.Position(ctx); err != nil {
		return
	}
	if p.pending.showVideo {
		seekable, sErr := p.pending.playback.player.IsSeekable(ctx)
		dur, dErr := p.pending.playback.player.Duration(ctx)
		if (sErr != nil && dErr != nil) || (sErr == nil && !seekable && (dErr != nil || dur <= 0)) {
			return
		}
	}

	// New mpv is ready: align to current room position, hand off, and close old mpv.
	target := state.Position
	if curPos, err := p.playback.Position(ctx); err == nil && math.Abs(curPos-target) < 1.5 {
		target = curPos
	}
	_ = p.pending.playback.Volume(ctx, volume)
	_ = p.pending.playback.player.SeekTo(ctx, target)
	waiting := playbackWaiting(state)
	if err := p.pending.playback.Pause(ctx, waiting); err != nil {
		p.closePending()
		failed := showVideo
		p.pendingFailedFor = &failed
		return
	}

	old := p.playback
	p.playback = p.pending.playback
	p.finished = p.pending.finished
	p.showVideo = p.pending.showVideo
	p.pending = nil
	p.pendingFailedFor = nil
	p.volume = volume
	p.paused = waiting
	p.ready = true
	p.lastGateOSD = ""
	p.revision = state.Revision
	p.roomSeekPosition, p.lastRoomSeek = target, time.Now()
	p.deadline = time.Now().Add(35 * time.Second)
	if old != nil {
		old.Close()
	}
}

func (p *roomPlayback) skip(status func(string), err error) {
	p.close()
	p.failed = true
	status(fmt.Sprintf("Parça açılamadı. %s · Sonraki parça bekleniyor.", roomMetadata(err.Error())))
}

func (p *roomPlayback) applyLocalControl(ctx context.Context, client *room.Client, state RoomState, showVideo bool, status func(string)) (RoomState, bool) {
	if p.playback == nil || !p.ready || !p.showVideo || !showVideo ||
		p.video != state.Video || p.trackSequence != state.TrackSequence {
		return state, false
	}
	cmd, waiting := p.localCommand(ctx, state)
	if cmd.Action == "" {
		return state, waiting
	}
	if !state.Owner && !state.CanControl {
		status("Bu odada oynatmayı yalnızca yönetici kontrol edebilir.")
		return state, false
	}
	updated, err := client.Control(ctx, cmd)
	if err != nil {
		status(err.Error())
		return state, false
	}
	return updated, false
}

func (p *roomPlayback) localCommand(ctx context.Context, state RoomState) (room.Command, bool) {
	select {
	case action := <-p.playback.session.RoomControls():
		if action == "toggle" {
			action = "pause"
			if state.Paused {
				action = "play"
			}
		}
		return room.Command{Action: action}, false
	default:
	}
	request, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	paused, err := p.playback.player.IsPaused(request)
	if err == nil && paused != p.paused {
		p.paused = paused
		if p.revision == state.Revision {
			action := "play"
			if paused {
				action = "pause"
			}
			return room.Command{Action: action}, false
		}
	}

	now := time.Now()
	select {
	case <-p.playback.session.Seeks():
		p.seekPendingUntil = now.Add(3 * time.Second)
	default:
	}
	if !now.Before(p.seekPendingUntil) || p.revision != state.Revision {
		p.seekPendingUntil = time.Time{}
		return room.Command{}, false
	}
	if seeking, err := p.playback.player.IsSeeking(request); err == nil && seeking {
		return room.Command{}, state.Owner || state.CanControl
	}
	position, err := p.playback.Position(request)
	if err != nil {
		return room.Command{}, state.Owner || state.CanControl
	}
	p.seekPendingUntil = time.Time{}
	if !p.isLocalSeek(state, position, now) {
		return room.Command{}, false
	}
	return room.Command{Action: "seek", Position: &position}, false
}

func (p *roomPlayback) isLocalSeek(state RoomState, position float64, now time.Time) bool {
	if math.Abs(position-state.Position) <= 0.25 {
		return false
	}
	if now.Sub(p.lastRoomSeek) <= 3*time.Second {
		elapsed := 0.0
		if !state.Paused {
			elapsed = now.Sub(p.lastRoomSeek).Seconds()
		}
		if position >= p.roomSeekPosition-0.5 && position <= p.roomSeekPosition+elapsed+0.5 {
			return false
		}
	}
	return true
}
