package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/localmedia"
	"github.com/kaset-player/kaset/internal/core/room"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

// ControlRoom sends a play, pause, seek or track command to a private room.
func (s *Service) ControlRoom(ctx context.Context, invite, action, input string, position *float64) error {
	client, err := room.Join(invite)
	if err != nil {
		return err
	}
	if action == "track" {
		input, err = youtube.VideoID(input)
		if err != nil {
			return err
		}
	}
	_, err = client.Control(ctx, room.Command{Action: action, Position: position, Video: input})
	return err
}

// JoinRoom follows room state until cancellation, keeping media on this device.
func (s *Service) JoinRoom(ctx context.Context, invite string, status func(string)) error {
	session, err := s.OpenRoomSession(ctx)
	if err != nil {
		return err
	}
	defer session.Close()
	return session.Follow(ctx, invite, status, nil, nil, nil, nil)
}

// TrustExternalMedia persists local approval for an external media URL across rooms.
func (s *Service) TrustExternalMedia(ctx context.Context, rawURL string) error {
	if _, err := room.ExternalTrack(rawURL); err != nil {
		return err
	}
	return config.TrustExternalMedia(ctx, rawURL)
}

// TrustedExternalMedia returns all locally approved external media URLs.
func (s *Service) TrustedExternalMedia() ([]string, error) {
	return config.TrustedExternalMedia()
}

// UpdateTrustedExternalMedia validates newURL and replaces oldURL in trusted_media.json.
func (s *Service) UpdateTrustedExternalMedia(ctx context.Context, oldURL, newURL string) error {
	if _, err := room.ExternalTrack(newURL); err != nil {
		return err
	}
	return config.ReplaceTrustedExternalMedia(ctx, oldURL, newURL)
}

// UntrustExternalMedia removes rawURL from locally approved external media URLs.
func (s *Service) UntrustExternalMedia(ctx context.Context, rawURL string) error {
	return config.UntrustExternalMedia(ctx, rawURL)
}

// ClearTrustedExternalMedia removes all locally approved external media URLs.
func (s *Service) ClearTrustedExternalMedia(ctx context.Context) error {
	return config.ClearTrustedExternalMedia(ctx)
}

// IsTrustedExternalMedia reports whether rawURL has already been locally approved.
func (s *Service) IsTrustedExternalMedia(rawURL string) bool {
	if rawURL == "" {
		return false
	}
	trusted, err := config.IsTrustedExternalMedia(rawURL)
	return err == nil && trusted
}

// RoomState is the shared playback timeline and queued tracks.
type RoomState = room.State

// SendRoomChat submits a chat message using the current room membership.
func (s *Service) SendRoomChat(ctx context.Context, invite, text string) error {
	client, err := room.Join(invite)
	if err != nil {
		return err
	}
	_, err = client.Control(ctx, room.Command{Action: "chat", Text: text})
	return err
}

func (s *Service) followRoom(ctx context.Context, client *room.Client, status func(string), update func(RoomState), volumeChanges <-chan int, videoChanges <-chan bool, approvals <-chan string) error {
	state, err := client.State(ctx)
	if err != nil {
		return err
	}
	if reason := s.PeerBlock(state.ServerVersion); reason != "" {
		if status != nil {
			status(reason)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(peerBlockGrace):
		}
		return fmt.Errorf("%w: %s", ErrPeerBlocked, reason)
	}
	prefs, err := s.Preferences()
	if err != nil {
		return err
	}
	ticker := time.NewTicker(750 * time.Millisecond)
	defer ticker.Stop()
	cache := newRoomAudioCache()
	defer cache.close()
	var playback roomPlayback
	defer playback.close()
	var disconnected bool
	var deadline time.Time
	volume := prefs.Volume
	var video bool
	var overlay roomChatOverlay
	overlay.observe(state.Chat, false)
	var approvedSource, blockedSource string
	var skippedReadySeq uint64
	for {
		select {
		case approvedSource = <-approvals:
		default:
		}
		select {
		case video = <-videoChanges:
		default:
		}
		select {
		case volume = <-volumeChanges:
		default:
		}
		if err == nil {
			state, waitingForSeek := playback.applyLocalControl(ctx, client, state, video, status)
			showOverlay := prefs.RoomChatOverlay && video && state.Video != "" && !disconnected
			overlay.observe(state.Chat, showOverlay)
			if update != nil {
				update(state)
			}
			if disconnected {
				status(i18n.T("app.room_reconnected"))
				disconnected = false
			}
			if state.Source != "" && !isExternalSourceAllowed(state.Source, approvedSource, config.IsTrustedExternalMedia) {
				playback.close()
				playback = roomPlayback{}
				if blockedSource != state.Source {
					blockedSource = state.Source
					status(i18n.T("app.room_external_waiting"))
				}
				sendImmediateReady(ctx, client, state, &skippedReadySeq)
			} else if state.Video != "" && !waitingForSeek {
				blockedSource = ""
				if playErr := playback.sync(ctx, s, client, cache, state, volume, video, status); playErr != nil && ctx.Err() == nil {
					playback.skip(status, playErr)
					sendImmediateReady(ctx, client, state, &skippedReadySeq)
				}
				if showOverlay && playback.ready {
					overlay.show(ctx, playback.playback, time.Now())
				}
			} else if state.Source == "" {
				blockedSource = ""
			}
		} else if errors.Is(err, room.ErrUnauthorized) {
			return err
		} else if !disconnected {
			disconnected = true
			deadline = time.Now().Add(time.Minute)
			status(i18n.T("app.room_disconnected"))
			if playErr := playback.pause(ctx); playErr != nil && ctx.Err() == nil {
				playback.skip(status, playErr)
			}
		} else if time.Now().After(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return nil
		case approvedSource = <-approvals:
		case <-ticker.C:
		}
		state, err = client.State(ctx)
		if ctx.Err() != nil {
			return nil
		}
	}
}

func sendImmediateReady(ctx context.Context, client *room.Client, state RoomState, sentSeq *uint64) {
	if client == nil || sentSeq == nil || !shouldSendReady(state, *sentSeq) {
		return
	}
	if _, err := client.Ready(ctx, state.TrackSequence); err == nil {
		*sentSeq = state.TrackSequence
	}
}

// QueueRoom resolves a video or playlist input and queues it in the room.
func (s *Service) QueueRoom(ctx context.Context, invite, input string, playlist bool, after *string) error {
	input = strings.TrimSpace(input)
	var results []youtube.Result
	var err error
	remoteID, remoteErr := youtube.PlaylistID(input)
	if playlist || remoteErr == nil {
		if remoteErr == nil {
			remote, err := s.resolveRoomPlaylist(ctx, remoteID)
			if err != nil {
				return err
			}
			results = remote.Entries
		} else {
			results, err = s.PlaylistResults(ctx, input)
			if err != nil {
				return err
			}
		}
	} else {
		id, err := youtube.VideoID(input)
		if err != nil {
			return s.queueExternalRoomTrack(ctx, invite, input, after)
		}
		result, err := s.youtube.Metadata(ctx, id)
		if err != nil {
			return err
		}
		results = []youtube.Result{result}
	}
	return s.QueueRoomTracks(ctx, invite, results, after)
}

func isExternalSourceAllowed(source, approvedSource string, checkTrusted func(string) (bool, error)) bool {
	if source == "" || source == approvedSource {
		return true
	}
	if checkTrusted == nil {
		return false
	}
	trusted, err := checkTrusted(source)
	return err == nil && trusted
}

func (s *Service) queueExternalRoomTrack(ctx context.Context, invite, rawURL string, after *string) error {
	return queueExternalRoomTrackWith(ctx, invite, rawURL, after, room.ValidateExternalHost, s.youtube.SimulateExternal)
}

func queueExternalRoomTrackWith(
	ctx context.Context,
	invite, rawURL string,
	after *string,
	validateHost func(context.Context, string) error,
	simulate func(context.Context, string) (string, error),
) error {
	track, err := room.ExternalTrack(rawURL)
	if err != nil {
		return err
	}
	if err := validateHost(ctx, rawURL); err != nil {
		return err
	}
	finalURL, err := simulate(ctx, rawURL)
	if err != nil {
		return err
	}
	if finalURL != "" && finalURL != rawURL {
		if err := validateHost(ctx, finalURL); err != nil {
			return err
		}
	}
	client, err := room.Join(invite)
	if err != nil {
		return err
	}
	state, err := client.State(ctx)
	if err != nil {
		return err
	}
	if !state.ExternalMedia {
		return i18n.Err("app.room_external_upgrade")
	}
	cmd := room.Command{Action: "append", Tracks: []room.Track{track}}
	if after != nil {
		cmd.Action, cmd.EntryID = "insert", *after
	}
	_, err = client.Control(ctx, cmd)
	return err
}

// QueueRoomPlaylist resolves a URL locally and calls ready before submitting its tracks.
func (s *Service) QueueRoomPlaylist(ctx context.Context, invite, input string, after *string, ready func(authenticated bool)) error {
	id, err := youtube.PlaylistID(input)
	if err != nil {
		return err
	}
	list, err := s.resolveRoomPlaylist(ctx, id)
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if ready != nil {
		ready(list.Authenticated)
	}
	return s.QueueRoomTracks(ctx, invite, list.Entries, after)
}

func (s *Service) resolveRoomPlaylist(ctx context.Context, id string) (youtube.Playlist, error) {
	settings, err := loadSettings()
	if err != nil {
		return youtube.Playlist{}, err
	}
	list, err := s.youtube.RoomPlaylist(ctx, id, settings.YouTube.CookiesFromBrowser, room.QueueLimit)
	if errors.Is(err, youtube.ErrPlaylistTooLarge) {
		return youtube.Playlist{}, i18n.Errorf("app.room_playlist_limit", room.QueueLimit, err)
	}
	return list, err
}

// QueueLocalRoomPlaylist adds a saved playlist in its local order.
func (s *Service) QueueLocalRoomPlaylist(ctx context.Context, invite, name string, after *string) error {
	tracks, err := s.PlaylistResults(ctx, name)
	if err != nil {
		return err
	}
	return s.QueueRoomTracks(ctx, invite, tracks, after)
}

// QueueRoomTracks sends resolved metadata, appending when after is nil.
func (s *Service) QueueRoomTracks(ctx context.Context, invite string, results []youtube.Result, after *string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(results) == 0 || len(results) > room.QueueLimit {
		return i18n.Errorf("app.room_batch_limit", room.QueueLimit)
	}
	client, err := room.Join(invite)
	if err != nil {
		return err
	}
	tracks := make([]room.Track, 0, len(results))
	checkedLocalCap := false
	for _, result := range results {
		if localmedia.IsLocalID(result.ID) {
			if !checkedLocalCap {
				state, stateErr := client.State(ctx)
				if stateErr != nil {
					return stateErr
				}
				if !state.LocalMedia {
					return ErrRoomLocalMediaUnsupported
				}
				checkedLocalCap = true
			}
			localTrack, buildErr := s.buildRoomLocalTrack(ctx, result.ID)
			if buildErr != nil {
				return buildErr
			}
			tracks = append(tracks, localTrack)
			continue
		}
		tracks = append(tracks, room.Track{
			Video: result.ID, Title: roomMetadata(result.Title), Artist: roomMetadata(result.Artist),
			Album: roomMetadata(result.Album), Thumbnail: room.ThumbnailURL(result.ID), Duration: min(7*24*3600, max(0, result.Duration)),
		})
	}
	cmd := room.Command{Action: "append", Tracks: tracks}
	if after != nil {
		cmd.Action, cmd.EntryID = "insert", *after
	}
	_, err = client.Control(ctx, cmd)
	return err
}

// RoomListing represents a room advertised by the public lobby.
type RoomListing = room.Listing

// ListRooms reads the rooms on a server.
func (s *Service) ListRooms(ctx context.Context, server string) ([]RoomListing, error) {
	directory, err := room.OpenDirectory(server)
	if err != nil {
		return nil, err
	}
	return directory.List(ctx)
}

func roomMetadata(value string) string {
	value = strings.ToValidUTF8(value, "")
	if len(value) <= 256 {
		return value
	}
	value = value[:256]
	for !utf8.ValidString(value) {
		value = value[:len(value)-1]
	}
	return value
}

// TrackDetails retrieves album and artwork metadata for the media controls.
func (s *Service) TrackDetails(ctx context.Context, id string) (youtube.Result, error) {
	id, err := youtube.VideoID(id)
	if err != nil {
		return youtube.Result{}, err
	}
	return s.youtube.Metadata(ctx, id)
}

// KickRoomMember invalidates one room membership if the caller is the owner.
func (s *Service) KickRoomMember(ctx context.Context, invite, memberID string) error {
	client, err := room.Join(invite)
	if err != nil {
		return err
	}
	_, err = client.Control(ctx, room.Command{Action: "kick", MemberID: memberID})
	return err
}

// ErrCreationKeyRequired is returned by a lobby with a private creation policy.
var ErrCreationKeyRequired = room.ErrCreationKeyRequired

// EditRoomQueue removes one pending entry or clears all pending entries.
func (s *Service) EditRoomQueue(ctx context.Context, invite, entryID string) error {
	client, err := room.Join(invite)
	if err != nil {
		return err
	}
	action := "remove"
	if entryID == "" {
		action = "clear"
	}
	_, err = client.Control(ctx, room.Command{Action: action, EntryID: entryID})
	return err
}
