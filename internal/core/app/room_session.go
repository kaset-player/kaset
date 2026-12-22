package app

import (
	"context"
	"sync"
	"time"

	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/room"
)

// ErrRoomSessionActive indicates that Kaset already holds the local room lock.
var ErrRoomSessionActive = i18n.Err("app.room_session_active")

// RoomSession reserves the machine's room slot and pins its local identity.
type RoomSession struct {
	service   *Service
	unlock    func()
	identity  config.RoomIdentity
	closeOnce sync.Once
}

// OpenRoomSession reserves a room slot before contacting the server.
func (s *Service) OpenRoomSession(ctx context.Context) (*RoomSession, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	unlock, err := reserveRoomLock()
	if err != nil {
		return nil, err
	}
	identity, err := config.LoadRoomIdentity()
	if err != nil {
		unlock()
		return nil, err
	}
	return &RoomSession{service: s, unlock: unlock, identity: identity}, nil
}

// Close releases the slot after playback and membership cleanup.
func (s *RoomSession) Close() {
	s.closeOnce.Do(s.unlock)
}

// Follow synchronizes playback until cancellation or an identity change.
func (s *RoomSession) Follow(ctx context.Context, invite string, status func(string), update func(RoomState), volumeChanges <-chan int, videoChanges <-chan bool, approvals <-chan string) error {
	client, err := room.Join(invite)
	if err != nil {
		return err
	}
	defer func() {
		leave, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		_ = client.Leave(leave)
	}()
	if err := s.identity.Verify(); err != nil {
		return err
	}
	follow, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	go func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-follow.Done():
				return
			case <-ticker.C:
				if err := s.identity.Verify(); err != nil {
					stop(err)
					return
				}
			}
		}
	}()
	err = s.service.followRoom(follow, client, status, update, volumeChanges, videoChanges, approvals)
	if cause := context.Cause(follow); cause != nil && ctx.Err() == nil {
		return cause
	}
	return err
}

// CreateRoom opens a room as its first member.
func (s *RoomSession) CreateRoom(ctx context.Context, server, name, username, password, creationKey string, everyone, everyoneControls bool) (string, error) {
	directory, err := room.OpenDirectory(server)
	if err != nil {
		return "", err
	}
	clientID := s.identity.ForOrigin(directory.Origin())
	return directory.Create(ctx, room.CreateRoom{Name: name, Username: username, ClientID: clientID, Password: password, CreationKey: creationKey, Everyone: everyone, EveryoneControls: everyoneControls})
}

// EnterRoom joins one listed room.
func (s *RoomSession) EnterRoom(ctx context.Context, server, id, username, password string) (string, error) {
	directory, err := room.OpenDirectory(server)
	if err != nil {
		return "", err
	}
	clientID := s.identity.ForOrigin(directory.Origin())
	return directory.Enter(ctx, id, username, clientID, password)
}
