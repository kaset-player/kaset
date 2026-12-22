// Package mpris exposes playback over the desktop D-Bus session bus.
package mpris

import (
	"context"
	"os"
	"strconv"
	"strings"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

const (
	base   = "org.mpris.MediaPlayer2"
	iface  = base + ".Player"
	object = dbus.ObjectPath("/org/mpris/MediaPlayer2")
)

// Config parameterizes the MPRIS D-Bus bus name and desktop identity per frontend.
type Config struct {
	BusName  string
	Identity string
}

// BusNameFor builds the full org.mpris.MediaPlayer2.<frontend> bus name.
func BusNameFor(frontend string) (string, error) {
	frontend = strings.TrimSpace(frontend)
	if strings.HasPrefix(frontend, base+".") {
		suffix := strings.TrimPrefix(frontend, base+".")
		if validBusLabel(suffix) {
			return frontend, nil
		}
		return "", i18n.Errorf("mpris.bus_name_invalid", frontend)
	}
	if !validBusLabel(frontend) {
		return "", i18n.Errorf("mpris.bus_name_invalid", frontend)
	}
	return base + "." + frontend, nil
}

func validBusLabel(label string) bool {
	if label == "" {
		return false
	}
	for i, r := range label {
		alpha := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_' || r == '-'
		digit := r >= '0' && r <= '9'
		if i == 0 && !alpha {
			return false
		}
		if !alpha && !digit {
			return false
		}
	}
	return true
}

func normalizeConfig(cfg Config) (Config, error) {
	busName, err := BusNameFor(cfg.BusName)
	if err != nil {
		return Config{}, err
	}
	identity := strings.TrimSpace(cfg.Identity)
	if identity == "" {
		identity = strings.TrimPrefix(busName, base+".")
	}
	return Config{BusName: busName, Identity: identity}, nil
}

// State is the currently published playback state.
type State struct {
	ID, Title, Artist, Album, Artwork, Status string
	Position, Duration                        float64
	Volume                                    int
	CanNext, CanPrevious, CanPlay, CanSeek    bool
}

// Action is a request made by a media controller.
type Action struct {
	Name  string
	Value float64
}

type controls struct{ send func(Action) }

func (c controls) Next() *dbus.Error      { return c.action("next", 0) }
func (c controls) Previous() *dbus.Error  { return c.action("previous", 0) }
func (c controls) Pause() *dbus.Error     { return c.action("pause", 0) }
func (c controls) PlayPause() *dbus.Error { return c.action("toggle", 0) }
func (c controls) Stop() *dbus.Error      { return c.action("stop", 0) }
func (c controls) Play() *dbus.Error      { return c.action("play", 0) }
func (c controls) seek(offset int64) *dbus.Error {
	return c.action("seek", float64(offset)/1e6)
}

func (c controls) action(name string, value float64) *dbus.Error {
	c.send(Action{name, value})
	return nil
}

// Server owns the MPRIS endpoint.
type Server struct {
	conn *dbus.Conn
	prop *prop.Properties
	last State
}

// Start opens a media endpoint with the given per-frontend Config if a desktop session bus is available.
func Start(ctx context.Context, cfg Config, send func(Action)) (*Server, error) {
	resolved, err := normalizeConfig(cfg)
	if err != nil {
		return nil, err
	}
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		return nil, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	server, err := export(conn, resolved, send)
	if err != nil {
		_ = conn.Close()
	}
	return server, err
}

func export(conn *dbus.Conn, cfg Config, send func(Action)) (*Server, error) {
	api := controls{send}
	emits := func(value any) *prop.Prop { return &prop.Prop{Value: value, Emit: prop.EmitTrue} }
	static := func(value any) *prop.Prop { return &prop.Prop{Value: value, Emit: prop.EmitConst} }
	properties := prop.Map{
		base: {
			"Identity": static(cfg.Identity), "CanQuit": static(false), "CanRaise": static(false),
			"HasTrackList": static(false), "SupportedUriSchemes": static([]string{"file", "https"}),
			"SupportedMimeTypes": static([]string{"audio/opus", "audio/mp4", "audio/mpeg"}),
		},
		iface: {
			"PlaybackStatus": emits("Stopped"), "Rate": static(1.0),
			"MinimumRate": static(1.0), "MaximumRate": static(1.0),
			"Metadata": emits(map[string]dbus.Variant{}), "Position": {Value: int64(0), Emit: prop.EmitFalse},
			"CanControl": static(true), "CanPlay": emits(false), "CanPause": emits(false),
			"CanSeek": emits(false), "CanGoNext": emits(false), "CanGoPrevious": emits(false),
			"Volume": {Value: 0.7, Writable: true, Emit: prop.EmitTrue, Callback: func(change *prop.Change) *dbus.Error {
				v := change.Value.(float64)
				if v < 0 || v != v {
					return dbus.MakeFailedError(i18n.Err("mpris.invalid_volume"))
				}
				return api.action("volume", min(1, v))
			}},
		},
	}
	props, err := prop.Export(conn, object, properties)
	if err != nil {
		return nil, err
	}
	methods := map[string]any{
		"Next": api.Next, "Previous": api.Previous, "Pause": api.Pause,
		"PlayPause": api.PlayPause, "Stop": api.Stop, "Play": api.Play, "Seek": api.seek,
	}
	if err := conn.ExportMethodTable(methods, object, iface); err != nil {
		return nil, err
	}
	node := &introspect.Node{Name: string(object), Interfaces: []introspect.Interface{
		{Name: base, Properties: props.Introspection(base)},
		{Name: iface, Methods: append(introspect.Methods(api), introspect.Method{Name: "Seek", Args: []introspect.Arg{{Name: "Offset", Type: "x", Direction: "in"}}}), Properties: props.Introspection(iface)},
		prop.IntrospectData,
		introspect.IntrospectData,
	}}
	if err := conn.Export(introspect.NewIntrospectable(node), object, "org.freedesktop.DBus.Introspectable"); err != nil {
		return nil, err
	}
	reply, err := conn.RequestName(cfg.BusName, dbus.NameFlagDoNotQueue)
	if err != nil {
		return nil, err
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		reply, err = conn.RequestName(cfg.BusName+".instance"+strconv.Itoa(os.Getpid()), dbus.NameFlagDoNotQueue)
		if err != nil {
			return nil, err
		}
		if reply != dbus.RequestNameReplyPrimaryOwner {
			return nil, i18n.Err("mpris.name_unavailable")
		}
	}
	return &Server{conn: conn, prop: props, last: State{Status: "Stopped", Volume: 70}}, nil
}

// Update publishes state changes. It must be called by a single owner.
func (s *Server) Update(state State) {
	last := s.last
	s.last = state
	if state.Status != last.Status {
		s.prop.SetMust(iface, "PlaybackStatus", state.Status)
	}
	if state.Volume != last.Volume {
		s.prop.SetMust(iface, "Volume", float64(state.Volume)/100)
	}
	if state.Position != last.Position {
		s.prop.SetMust(iface, "Position", int64(state.Position*1e6))
	}
	if state.ID != last.ID || state.Title != last.Title || state.Artist != last.Artist || state.Album != last.Album || state.Artwork != last.Artwork || state.Duration != last.Duration {
		id := strings.ReplaceAll(state.ID, "-", "_")
		metadata := make(map[string]dbus.Variant)
		if id != "" {
			metadata["mpris:trackid"] = dbus.MakeVariant(dbus.ObjectPath(string(object) + "/track_" + id))
			metadata["xesam:title"] = dbus.MakeVariant(state.Title)
			metadata["xesam:artist"] = dbus.MakeVariant([]string{state.Artist})
			if state.Album != "" {
				metadata["xesam:album"] = dbus.MakeVariant(state.Album)
			}
			if state.Artwork != "" {
				metadata["mpris:artUrl"] = dbus.MakeVariant(state.Artwork)
			}
			metadata["mpris:length"] = dbus.MakeVariant(int64(state.Duration * 1e6))
		}
		s.prop.SetMust(iface, "Metadata", metadata)
	}
	for _, v := range []struct {
		name     string
		old, new bool
	}{
		{"CanPlay", last.CanPlay, state.CanPlay},
		{"CanPause", last.CanPlay, state.CanPlay},
		{"CanSeek", last.CanSeek, state.CanSeek},
		{"CanGoNext", last.CanNext, state.CanNext},
		{"CanGoPrevious", last.CanPrevious, state.CanPrevious},
	} {
		if v.old != v.new {
			s.prop.SetMust(iface, v.name, v.new)
		}
	}
}

// Close releases the D-Bus name.
func (s *Server) Close() error { return s.conn.Close() }
