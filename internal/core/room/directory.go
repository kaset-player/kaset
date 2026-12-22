package room

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/version"
)

// ErrCreationKeyRequired indicates that the server explicitly restricts room creation.
var ErrCreationKeyRequired = i18n.Err("room.creation_key_required")

// Directory connects to a server's public lobby.
type Directory struct {
	base string
	http *http.Client
}

// OpenDirectory validates a server URL.
func OpenDirectory(input string) (*Directory, error) {
	base, err := BaseURL(input)
	if err != nil {
		return nil, err
	}
	return &Directory{base: base, http: newHTTPClient()}, nil
}

// Origin returns the canonical base URL of the lobby.
func (d *Directory) Origin() string { return d.base }

// List queries the available rooms.
func (d *Directory) List(ctx context.Context) ([]Listing, error) {
	var rooms []Listing
	err := d.call(ctx, http.MethodGet, LobbyEndpoint, nil, &rooms)
	return rooms, err
}

// Create makes a room and returns a private internal membership reference.
func (d *Directory) Create(ctx context.Context, input CreateRoom) (string, error) {
	return d.enter(ctx, LobbyEndpoint, input)
}

// Enter joins an existing room with the supplied password.
func (d *Directory) Enter(ctx context.Context, id, username, clientID, password string) (string, error) {
	if !validToken(id) {
		return "", i18n.Err("room.invalid_room_id")
	}
	return d.enter(ctx, memberPath(id)+"/join", struct {
		Username string `json:"username"`
		ClientID string `json:"client_id"`
		Password string `json:"password,omitempty"`
	}{username, clientID, password})
}

func (d *Directory) enter(ctx context.Context, path string, input any) (string, error) {
	var member admission
	if err := d.call(ctx, http.MethodPost, path, input, &member); err != nil {
		return "", err
	}
	if !validToken(member.ID) || !validToken(member.Token) {
		return "", i18n.Err("room.membership_unreadable")
	}
	return d.base + memberPath(member.ID) + "#" + member.Token, nil
}

func (d *Directory) call(ctx context.Context, method, path string, input, output any) error {
	var body io.Reader
	if input != nil {
		data, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, d.base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set(readyGateHeader, "1")
	req.Header.Set(clientVersionHeader, version.Number)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := d.http.Do(req)
	if err != nil {
		return i18n.Errorf("room.server_err", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		err := roomResponseError(res, i18n.T("room.lobby_http", res.StatusCode))
		if method == http.MethodPost && path == LobbyEndpoint && res.StatusCode == http.StatusForbidden &&
			(res.Header.Get("X-Kaset-Creation-Key") == "required" || err.Error() == "sunucu oda oluşturma anahtarı gerekli veya yanlış" || err.Error() == ErrCreationKeyRequired.Error()) {
			return ErrCreationKeyRequired
		}
		return err
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 128<<10)).Decode(output); err != nil {
		return i18n.Errorf("room.lobby_unreadable", err)
	}
	return nil
}

type admission struct {
	ID    string `json:"id"`
	Token string `json:"token"`
}

func memberPath(id string) string { return fmt.Sprintf("%s/%s", LobbyEndpoint, id) }
