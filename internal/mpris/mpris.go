package mpris

import (
	"fmt"
	"strings"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

const (
	busName   = "org.mpris.MediaPlayer2.ciel"
	objPath   = dbus.ObjectPath("/org/mpris/MediaPlayer2")
	rootIface = "org.mpris.MediaPlayer2"
	playIface = "org.mpris.MediaPlayer2.Player"
)

type Action int

const (
	ActionPlayPause Action = iota
	ActionNext
	ActionPrev
	ActionStop
	ActionQuit
)

type Server struct {
	conn  *dbus.Conn
	props *prop.Properties
}

type rootHandler struct {
	onAction func(Action)
}

func (r rootHandler) Raise() *dbus.Error { return nil }
func (r rootHandler) Quit() *dbus.Error {
	if r.onAction != nil {
		r.onAction(ActionQuit)
	}
	return nil
}

type playerHandler struct {
	onAction func(Action)
}

func (p playerHandler) PlayPause() *dbus.Error { p.emit(ActionPlayPause); return nil }
func (p playerHandler) Play() *dbus.Error      { p.emit(ActionPlayPause); return nil }
func (p playerHandler) Pause() *dbus.Error     { p.emit(ActionPlayPause); return nil }
func (p playerHandler) Next() *dbus.Error      { p.emit(ActionNext); return nil }
func (p playerHandler) Previous() *dbus.Error  { p.emit(ActionPrev); return nil }
func (p playerHandler) Stop() *dbus.Error      { p.emit(ActionStop); return nil }
func (p playerHandler) Seek(int64) *dbus.Error { return nil }

func (p playerHandler) emit(a Action) {
	if p.onAction != nil {
		p.onAction(a)
	}
}

func Start(onAction func(Action)) (*Server, error) {
	conn, err := dbus.SessionBus()
	if err != nil {
		return nil, err
	}

	reply, err := conn.RequestName(busName, dbus.NameFlagDoNotQueue)
	if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		_ = conn.Close()
		return nil, fmt.Errorf("request dbus name %s: %w", busName, err)
	}

	_ = conn.Export(rootHandler{onAction: onAction}, objPath, rootIface)
	_ = conn.Export(playerHandler{onAction: onAction}, objPath, playIface)

	propsSpec := map[string]map[string]*prop.Prop{
		rootIface: {
			"CanQuit":      {Value: true, Emit: prop.EmitTrue},
			"CanRaise":     {Value: false, Emit: prop.EmitTrue},
			"HasTrackList": {Value: false, Emit: prop.EmitTrue},
			"Identity":     {Value: "Ciel", Emit: prop.EmitTrue},
			"DesktopEntry": {Value: "ciel", Emit: prop.EmitTrue},
		},
		playIface: {
			"PlaybackStatus": {Value: "Stopped", Emit: prop.EmitTrue},
			"Metadata":       {Value: map[string]dbus.Variant{}, Emit: prop.EmitTrue},
			"Volume":         {Value: 1.0, Emit: prop.EmitTrue},
			"CanGoNext":      {Value: true, Emit: prop.EmitTrue},
			"CanGoPrevious":  {Value: true, Emit: prop.EmitTrue},
			"CanPlay":        {Value: true, Emit: prop.EmitTrue},
			"CanPause":       {Value: true, Emit: prop.EmitTrue},
			"CanSeek":        {Value: false, Emit: prop.EmitTrue},
			"CanControl":     {Value: true, Emit: prop.EmitTrue},
		},
	}

	props, err := prop.Export(conn, objPath, propsSpec)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}

	node := &introspect.Node{
		Name: string(objPath),
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			prop.IntrospectData,
			{Name: rootIface, Methods: introspect.Methods(rootHandler{}), Properties: props.Introspection(rootIface)},
			{Name: playIface, Methods: introspect.Methods(playerHandler{}), Properties: props.Introspection(playIface)},
		},
	}
	_ = conn.Export(introspect.NewIntrospectable(node), objPath, "org.freedesktop.DBus.Introspectable")

	return &Server{conn: conn, props: props}, nil
}

func (s *Server) Update(status, trackID, title, artist string, durationSec int) {
	if s == nil || s.props == nil {
		return
	}
	safeID := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			return r
		}
		return '_'
	}, trackID)
	if safeID == "" {
		safeID = "none"
	}

	meta := map[string]dbus.Variant{
		"mpris:trackid": dbus.MakeVariant(dbus.ObjectPath("/org/mpris/MediaPlayer2/ciel/" + safeID)),
		"xesam:title":   dbus.MakeVariant(title),
		"mpris:length":  dbus.MakeVariant(int64(durationSec) * 1_000_000),
	}
	if artist != "" {
		meta["xesam:artist"] = dbus.MakeVariant([]string{artist})
	}

	s.props.SetMust(playIface, "PlaybackStatus", status)
	s.props.SetMust(playIface, "Metadata", meta)
}

func (s *Server) Close() {
	if s != nil && s.conn != nil {
		_ = s.conn.Close()
	}
}
