package room

import (
	"bytes"

	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/kaset-player/kaset-protocol"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/version"
)

// Client accesses a room using the credential in its invitation fragment.
type Client struct {
	endpoint, token string
	http            *http.Client
}

// Join validates an invite without sending its credential in the request URL.
func Join(invite string) (*Client, error) {
	u, err := url.Parse(invite)
	if err != nil || !protocol.ValidOrigin(u) || u.Path != Endpoint && !validMemberPath(u.Path) {
		return nil, i18n.Err("room.invalid_invite")
	}
	token := u.Fragment
	credential, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(credential) != 32 {
		return nil, i18n.Err("room.invalid_key")
	}
	u.Fragment, u.RawFragment = "", ""
	return &Client{endpoint: u.String(), token: token, http: &http.Client{
		Timeout:       3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

// State reads the timeline and estimates its position when the response arrives.
func (c *Client) State(ctx context.Context) (State, error) {
	start := time.Now()
	state, err := c.request(ctx, http.MethodGet, nil)
	if err == nil && !state.Paused {
		latency := time.Since(start).Seconds() / 2
		state.Position += max(0, latency-state.StartsIn)
		state.StartsIn = max(0, state.StartsIn-latency)
	}
	return state, err
}

// Control sends an owner command.
func (c *Client) Control(ctx context.Context, cmd Command) (State, error) {
	data, err := json.Marshal(cmd)
	if err != nil {
		return State{}, err
	}
	return c.request(ctx, http.MethodPost, bytes.NewReader(data))
}

// Ready informs the room server that this device is ready to start TrackSequence.
func (c *Client) Ready(ctx context.Context, sequence uint64) (State, error) {
	return c.Control(ctx, Command{Action: "ready", Sequence: sequence})
}

func (c *Client) request(ctx context.Context, method string, body io.Reader) (State, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.endpoint, body)
	if err != nil {
		return State{}, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set(externalMediaHeader, "1")
	req.Header.Set(localMediaHeader, "1")
	req.Header.Set(readyGateHeader, "1")
	req.Header.Set(clientVersionHeader, version.Number)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return State{}, i18n.Errorf("room.server_err", err)
	}
	defer func() { _ = res.Body.Close() }()
	switch res.StatusCode {
	case http.StatusNotFound:
		endpoint, err := url.Parse(c.endpoint)
		if err == nil && validMemberPath(endpoint.Path) {
			return State{}, ErrUnauthorized
		}
		return State{}, roomResponseError(res, i18n.T("room.not_found"))
	case http.StatusUnauthorized:
		return State{}, ErrUnauthorized
	case http.StatusForbidden:
		return State{}, roomResponseError(res, i18n.T("room.permission_required"))
	case http.StatusOK:
	default:
		return State{}, roomResponseError(res, i18n.T("room.server_http", res.StatusCode))
	}
	var state State
	err = json.NewDecoder(io.LimitReader(res.Body, 1024<<10)).Decode(&state)
	activeValid := state.Video == "" || validTrackMedia(Track{Video: state.Video, Source: state.Source, Local: state.Local})
	if err != nil || !activeValid || (state.Video == "" && (state.Source != "" || state.Local != nil)) || state.Position < 0 || math.IsInf(state.Position, 0) || state.StartsIn < 0 || state.StartsIn > 10 || state.Revision == 0 {
		return State{}, i18n.Err("room.state_unreadable")
	}
	if state.Gate != nil {
		if state.Gate.Ready < 0 || state.Gate.Total < 0 || state.Gate.Ready > state.Gate.Total ||
			state.Gate.ExpiresIn < 0 || math.IsNaN(state.Gate.ExpiresIn) || math.IsInf(state.Gate.ExpiresIn, 0) {
			return State{}, i18n.Err("room.state_unreadable")
		}
	}
	for _, track := range state.Queue {
		if (track.Source != "" || track.Local != nil) && !validTrackMedia(track) {
			return State{}, i18n.Err("room.state_unreadable")
		}
	}
	if state.ChatVersion != chatVersion {
		state.Chat = nil
	} else {
		state.Chat = state.Chat[max(0, len(state.Chat)-chatHistoryLimit):]
		state.Chat = slices.DeleteFunc(state.Chat, func(message ChatMessage) bool {
			return message.ID == 0
		})
		for i := range state.Chat {
			message := &state.Chat[i]
			message.Username = cleanChatText(message.Username)
			message.Text = cleanChatText(message.Text)
			if utf8.RuneCountInString(message.Text) > chatTextLimit {
				message.Text = string([]rune(message.Text)[:chatTextLimit])
			}
		}
	}
	return state, nil
}

func newHTTPClient() *http.Client {
	return &http.Client{
		Timeout:       3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func validMemberPath(path string) bool {
	id, ok := strings.CutPrefix(path, LobbyEndpoint+"/")
	return ok && validToken(id)
}

func roomResponseError(res *http.Response, fallback string) error {
	switch res.StatusCode {
	case http.StatusBadRequest, http.StatusForbidden, http.StatusTooManyRequests, http.StatusConflict,
		http.StatusUnsupportedMediaType, http.StatusUpgradeRequired, http.StatusServiceUnavailable:
		message, err := io.ReadAll(io.LimitReader(res.Body, 256))
		if err == nil && strings.TrimSpace(string(message)) != "" {
			return fmt.Errorf("%s", cleanChatText(string(message)))
		}
	}
	return fmt.Errorf("%s", fallback)
}

// Leave releases a lobby membership and transfers ownership if applicable.
func (c *Client) Leave(ctx context.Context) error {
	u, err := url.Parse(c.endpoint)
	if err != nil || !validMemberPath(u.Path) {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusNoContent && res.StatusCode != http.StatusUnauthorized {
		return roomResponseError(res, i18n.T("room.leave_failed"))
	}
	return nil
}
