package mpris

import (
	"fmt"
	"strings"
	"sync"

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
	ActionPlay
	ActionPause
	ActionNext
	ActionPrev
	ActionStop
	ActionQuit
)

type Server struct {
	conn  *dbus.Conn
	props *prop.Properties

	mu           sync.RWMutex
	onSeek       func(deltaSec int)
	onSetPos     func(posSec int)
	onSetVolume  func(vol float64)
	onSetShuffle func(on bool)
	onSetLoop    func(repeat string)
}

func (s *Server) SetSeekHandler(fn func(deltaSec int))   { s.mu.Lock(); s.onSeek = fn; s.mu.Unlock() }
func (s *Server) SetPositionHandler(fn func(posSec int)) { s.mu.Lock(); s.onSetPos = fn; s.mu.Unlock() }
func (s *Server) SetVolumeHandler(fn func(vol float64)) {
	s.mu.Lock()
	s.onSetVolume = fn
	s.mu.Unlock()
}
func (s *Server) SetShuffleHandler(fn func(on bool))    { s.mu.Lock(); s.onSetShuffle = fn; s.mu.Unlock() }
func (s *Server) SetLoopHandler(fn func(repeat string)) { s.mu.Lock(); s.onSetLoop = fn; s.mu.Unlock() }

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
	srv      *Server
	onAction func(Action)
}

// seekOffset is a distinct named int64 so the D-Bus Seek method keeps its
// MPRIS "x" signature without tripping go vet's io.Seeker stdmethods check.
type seekOffset int64

func (p playerHandler) PlayPause() *dbus.Error { p.emit(ActionPlayPause); return nil }
func (p playerHandler) Play() *dbus.Error      { p.emit(ActionPlay); return nil }
func (p playerHandler) Pause() *dbus.Error     { p.emit(ActionPause); return nil }
func (p playerHandler) Next() *dbus.Error      { p.emit(ActionNext); return nil }
func (p playerHandler) Previous() *dbus.Error  { p.emit(ActionPrev); return nil }
func (p playerHandler) Stop() *dbus.Error      { p.emit(ActionStop); return nil }

func (p playerHandler) Seek(offset seekOffset) *dbus.Error {
	p.srv.mu.RLock()
	fn := p.srv.onSeek
	p.srv.mu.RUnlock()
	if fn != nil {
		fn(int(int64(offset) / 1_000_000))
	}
	return nil
}

func (p playerHandler) SetPosition(_ dbus.ObjectPath, posUS int64) *dbus.Error {
	if posUS < 0 {
		posUS = 0
	}
	p.srv.mu.RLock()
	fn := p.srv.onSetPos
	p.srv.mu.RUnlock()
	if fn != nil {
		fn(int(posUS / 1_000_000))
	}
	return nil
}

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

	srv := &Server{conn: conn}

	_ = conn.Export(rootHandler{onAction: onAction}, objPath, rootIface)
	_ = conn.Export(playerHandler{srv: srv, onAction: onAction}, objPath, playIface)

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
			"Position":       {Value: int64(0), Emit: prop.EmitFalse},
			"Rate":           {Value: 1.0, Emit: prop.EmitTrue},
			"Volume": {
				Value:    1.0,
				Writable: true,
				Emit:     prop.EmitTrue,
				Callback: func(c *prop.Change) *dbus.Error {
					v, ok := c.Value.(float64)
					if !ok {
						return nil
					}
					if v < 0 {
						v = 0
					}
					if v > 1 {
						v = 1
					}
					srv.mu.RLock()
					fn := srv.onSetVolume
					srv.mu.RUnlock()
					if fn != nil {
						fn(v)
					}
					return nil
				},
			},
			"Shuffle": {
				Value:    false,
				Writable: true,
				Emit:     prop.EmitTrue,
				Callback: func(c *prop.Change) *dbus.Error {
					on, ok := c.Value.(bool)
					if !ok {
						return nil
					}
					srv.mu.RLock()
					fn := srv.onSetShuffle
					srv.mu.RUnlock()
					if fn != nil {
						fn(on)
					}
					return nil
				},
			},
			"LoopStatus": {
				Value:    "None",
				Writable: true,
				Emit:     prop.EmitTrue,
				Callback: func(c *prop.Change) *dbus.Error {
					ls, ok := c.Value.(string)
					if !ok {
						return nil
					}
					srv.mu.RLock()
					fn := srv.onSetLoop
					srv.mu.RUnlock()
					if fn != nil {
						fn(RepeatFromLoopStatus(ls))
					}
					return nil
				},
			},
			"CanGoNext":     {Value: true, Emit: prop.EmitTrue},
			"CanGoPrevious": {Value: true, Emit: prop.EmitTrue},
			"CanPlay":       {Value: true, Emit: prop.EmitTrue},
			"CanPause":      {Value: true, Emit: prop.EmitTrue},
			"CanSeek":       {Value: true, Emit: prop.EmitTrue},
			"CanControl":    {Value: true, Emit: prop.EmitTrue},
		},
	}

	props, err := prop.Export(conn, objPath, propsSpec)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	srv.props = props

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

	return srv, nil
}

func (s *Server) Update(status, trackID, title, artist string, durationSec int) {
	s.UpdateFull(status, trackID, title, artist, "", durationSec, 0, 1.0, false, "off")
}

func (s *Server) UpdateFull(status, trackID, title, artist, artURL string, durationSec, posSec int, volume float64, shuffle bool, repeat string) {
	if s == nil || s.props == nil {
		return
	}
	safeID := safeTrackID(trackID)

	meta := map[string]dbus.Variant{
		"mpris:trackid": dbus.MakeVariant(dbus.ObjectPath("/org/mpris/MediaPlayer2/ciel/" + safeID)),
		"xesam:title":   dbus.MakeVariant(title),
		"mpris:length":  dbus.MakeVariant(int64(durationSec) * 1_000_000),
	}
	if artist != "" {
		meta["xesam:artist"] = dbus.MakeVariant([]string{artist})
	}
	if artURL != "" {
		meta["mpris:artUrl"] = dbus.MakeVariant(artURL)
	}
	if volume < 0 {
		volume = 0
	}
	if volume > 1 {
		volume = 1
	}

	s.props.SetMust(playIface, "PlaybackStatus", status)
	s.props.SetMust(playIface, "Metadata", meta)
	s.props.SetMust(playIface, "Position", int64(max(0, posSec))*1_000_000)
	s.props.SetMust(playIface, "Volume", volume)
	s.props.SetMust(playIface, "Shuffle", shuffle)
	s.props.SetMust(playIface, "LoopStatus", LoopStatusFromRepeat(repeat))
}

func (s *Server) UpdatePosition(posSec int) {
	if s == nil || s.props == nil {
		return
	}
	s.props.SetMust(playIface, "Position", int64(max(0, posSec))*1_000_000)
}

func (s *Server) EmitSeeked(posSec int) {
	if s == nil || s.conn == nil {
		return
	}
	_ = s.conn.Emit(objPath, playIface+".Seeked", int64(max(0, posSec))*1_000_000)
}

func (s *Server) Close() {
	if s != nil && s.conn != nil {
		_ = s.conn.Close()
	}
}

func LoopStatusFromRepeat(repeat string) string {
	switch strings.ToLower(strings.TrimSpace(repeat)) {
	case "one":
		return "Track"
	case "all":
		return "Playlist"
	default:
		return "None"
	}
}

func RepeatFromLoopStatus(ls string) string {
	switch strings.ToLower(strings.TrimSpace(ls)) {
	case "track":
		return "one"
	case "playlist":
		return "all"
	default:
		return "off"
	}
}

func safeTrackID(trackID string) string {
	safeID := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			return r
		}
		return '_'
	}, trackID)
	if safeID == "" {
		return "none"
	}
	return safeID
}
