package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/library"
	"github.com/kaset-player/kaset/internal/core/localmedia"
	"github.com/kaset-player/kaset/internal/core/room"
)

// ErrRoomLocalMediaUnsupported indicates the room server does not advertise X-Kaset-Local-Media.
var ErrRoomLocalMediaUnsupported = i18n.Err("app.room_local_unsupported")

// RoomLocalMatch describes the outcome of matching a room LocalDescriptor against the local library.
type RoomLocalMatch struct {
	Kind           localmedia.MatchKind
	TrackID        string
	CandidateTitle string
	Approved       bool
}

func remoteDescriptorKey(desc *room.LocalDescriptor) string {
	if desc == nil {
		return ""
	}
	if desc.SHA256 != "" {
		return "sha256:" + strings.ToLower(desc.SHA256)
	}
	return fmt.Sprintf("meta:%s|%s|%s|%d|%d",
		localmedia.NormalizeText(desc.Title),
		localmedia.NormalizeText(desc.Artist),
		localmedia.NormalizeText(desc.Album),
		desc.DurationMS,
		desc.Size,
	)
}

func (s *Service) buildRoomLocalTrack(ctx context.Context, trackID string) (room.Track, error) {
	settings, err := loadSettings()
	if err != nil {
		return room.Track{}, err
	}
	db, err := openLibrary(ctx)
	if err != nil {
		return room.Track{}, err
	}
	defer func() { _ = db.Close() }()

	track, err := db.TrackByID(ctx, trackID)
	if err != nil {
		return room.Track{}, i18n.Errorf("app.local_track_not_found_err", err)
	}
	if track.Missing || !regularFile(track.Path) {
		return room.Track{}, i18n.Err("app.local_file_missing")
	}
	hash := ""
	if settings.LocalMedia.ShareHash {
		hash = track.SHA256
		if hash == "" {
			computed, hashErr := localmedia.ComputeSHA256(ctx, track.Path)
			if hashErr == nil {
				hash = computed
				_ = db.UpdateTrackSHA256(ctx, track.ID, computed)
			}
		}
	}
	desc := room.LocalDescriptor{
		Kind:       "local",
		Title:      roomMetadata(track.Title),
		Artist:     roomMetadata(track.Artist),
		Album:      roomMetadata(track.Album),
		DurationMS: int64(track.Duration * 1000),
		Size:       track.FileSize,
		SHA256:     hash,
	}
	return room.LocalTrack(desc)
}

// ResolveRoomLocalTrack matches a room LocalDescriptor against the user's local library.
// Previously approved probable matches are returned with Approved=true.
func (s *Service) ResolveRoomLocalTrack(ctx context.Context, desc *room.LocalDescriptor) (RoomLocalMatch, error) {
	if desc == nil {
		return RoomLocalMatch{}, nil
	}
	db, err := openLibrary(ctx)
	if err != nil {
		return RoomLocalMatch{}, err
	}
	defer func() { _ = db.Close() }()

	key := remoteDescriptorKey(desc)
	if approvedID, err := db.LocalMatchApproval(ctx, key); err == nil && approvedID != "" {
		if tr, tErr := db.TrackByID(ctx, approvedID); tErr == nil && !tr.Missing && regularFile(tr.Path) {
			return RoomLocalMatch{
				Kind:           localmedia.MatchProbable,
				TrackID:        tr.ID,
				CandidateTitle: tr.Title,
				Approved:       true,
			}, nil
		}
	}

	tracks, err := db.LocalTracks(ctx, false)
	if err != nil {
		return RoomLocalMatch{}, err
	}
	candidates := make([]localmedia.Candidate, 0, len(tracks))
	for _, t := range tracks {
		if !regularFile(t.Path) {
			continue
		}
		sha := t.SHA256
		// Lazily compute SHA-256 only for size-matching candidates when remote sent a hash.
		if desc.SHA256 != "" && sha == "" && (desc.Size == 0 || t.FileSize == desc.Size) {
			if computed, hashErr := localmedia.ComputeSHA256(ctx, t.Path); hashErr == nil {
				sha = computed
				_ = db.UpdateTrackSHA256(ctx, t.ID, computed)
			}
		}
		candidates = append(candidates, localmedia.Candidate{
			ID:         t.ID,
			Title:      t.Title,
			Artist:     t.Artist,
			Album:      t.Album,
			DurationMS: int64(t.Duration * 1000),
			Size:       t.FileSize,
			SHA256:     sha,
		})
	}

	match := localmedia.MatchDescriptor(localmedia.Descriptor{
		Title:      desc.Title,
		Artist:     desc.Artist,
		Album:      desc.Album,
		DurationMS: desc.DurationMS,
		Size:       desc.Size,
		SHA256:     desc.SHA256,
	}, candidates)

	return RoomLocalMatch{
		Kind:           match.Kind,
		TrackID:        match.Candidate.ID,
		CandidateTitle: match.Candidate.Title,
		Approved:       match.Kind == localmedia.MatchExact,
	}, nil
}

// ApproveRoomLocalMatch persists the user's one-time confirmation for a probable local match.
func (s *Service) ApproveRoomLocalMatch(ctx context.Context, desc *room.LocalDescriptor, trackID string) error {
	key := remoteDescriptorKey(desc)
	if key == "" || trackID == "" {
		return i18n.Err("app.local_approval_invalid")
	}
	db, err := openLibrary(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	if _, err := db.TrackByID(ctx, trackID); err != nil {
		if errors.Is(err, library.ErrNotFound) {
			return i18n.Err("app.local_track_not_found")
		}
		return err
	}
	return db.SaveLocalMatchApproval(ctx, key, trackID)
}
