//go:build linux && !android

package mediasession

import (
	"net/url"
	"sync"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"

	"github.com/jdbnet/icetray/logger"
)

const (
	mprisPath = "/org/mpris/MediaPlayer2"
	mprisRoot = "org.mpris.MediaPlayer2"
	mprisPlay = "org.mpris.MediaPlayer2.Player"
	mprisBus  = "org.mpris.MediaPlayer2.icetray"
)

type mprisRootObj struct{}

func (mprisRootObj) Raise() *dbus.Error { return nil }
func (mprisRootObj) Quit() *dbus.Error  { return nil }

type mprisPlayerObj struct {
	cmds Commands
}

func (p mprisPlayerObj) Next() *dbus.Error {
	if p.cmds != nil {
		p.cmds.MediaNext()
	}
	return nil
}

func (p mprisPlayerObj) Previous() *dbus.Error {
	if p.cmds != nil {
		p.cmds.MediaPrevious()
	}
	return nil
}

func (p mprisPlayerObj) Pause() *dbus.Error {
	if p.cmds != nil {
		p.cmds.MediaPause()
	}
	return nil
}

func (p mprisPlayerObj) PlayPause() *dbus.Error {
	if p.cmds != nil {
		p.cmds.MediaPlayPause()
	}
	return nil
}

func (p mprisPlayerObj) Stop() *dbus.Error {
	if p.cmds != nil {
		p.cmds.MediaStop()
	}
	return nil
}

func (p mprisPlayerObj) Play() *dbus.Error {
	if p.cmds != nil {
		p.cmds.MediaPlay()
	}
	return nil
}

func (p mprisPlayerObj) Seek(int64) *dbus.Error { return nil }

func (p mprisPlayerObj) SetPosition(dbus.ObjectPath, int64) *dbus.Error { return nil }

func (p mprisPlayerObj) OpenUri(string) *dbus.Error { return nil }

var (
	linuxMu   sync.Mutex
	linuxConn *dbus.Conn
	linuxProp *prop.Properties
)

func Open(cmds Commands) {
	linuxMu.Lock()
	defer linuxMu.Unlock()
	if linuxConn != nil {
		return
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		logger.LogError("MPRIS session bus", err)
		return
	}
	reply, err := conn.RequestName(mprisBus, dbus.NameFlagDoNotQueue)
	if err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		_ = conn.Close()
		if err != nil {
			logger.LogError("MPRIS name", err)
		}
		return
	}
	player := mprisPlayerObj{cmds: cmds}
	propspec := prop.Map{
		mprisRoot: {
			"Identity":            {Value: "IceTray", Emit: prop.EmitConst},
			"CanQuit":             {Value: false, Emit: prop.EmitConst},
			"CanRaise":            {Value: false, Emit: prop.EmitConst},
			"HasTrackList":        {Value: false, Emit: prop.EmitConst},
			"SupportedUriSchemes": {Value: []string{"http", "https"}, Emit: prop.EmitConst},
			"SupportedMimeTypes":  {Value: []string{"audio/mpeg", "audio/aac", "audio/ogg", "audio/flac"}, Emit: prop.EmitConst},
		},
		mprisPlay: {
			"PlaybackStatus": {Value: "Stopped", Emit: prop.EmitTrue},
			"Metadata":       {Value: map[string]dbus.Variant{}, Emit: prop.EmitTrue},
			"CanGoNext":      {Value: false, Emit: prop.EmitTrue},
			"CanGoPrevious":  {Value: false, Emit: prop.EmitTrue},
			"CanPlay":        {Value: true, Emit: prop.EmitConst},
			"CanPause":       {Value: true, Emit: prop.EmitConst},
			"CanSeek":        {Value: false, Emit: prop.EmitConst},
			"CanControl":     {Value: true, Emit: prop.EmitConst},
		},
	}
	properties, err := prop.Export(conn, mprisPath, propspec)
	if err != nil {
		_ = conn.Close()
		logger.LogError("MPRIS properties", err)
		return
	}
	if err := conn.Export(mprisRootObj{}, mprisPath, mprisRoot); err != nil {
		_ = conn.Close()
		logger.LogError("MPRIS root", err)
		return
	}
	if err := conn.Export(player, mprisPath, mprisPlay); err != nil {
		_ = conn.Close()
		logger.LogError("MPRIS player", err)
		return
	}
	node := &introspect.Node{
		Name: mprisPath,
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			{
				Name:       mprisRoot,
				Methods:    introspect.Methods(mprisRootObj{}),
				Properties: properties.Introspection(mprisRoot),
			},
			{
				Name:       mprisPlay,
				Methods:    introspect.Methods(player),
				Properties: properties.Introspection(mprisPlay),
			},
		},
	}
	_ = conn.Export(introspect.NewIntrospectable(node), mprisPath, "org.freedesktop.DBus.Introspectable")
	linuxConn = conn
	linuxProp = properties
}

func Update(snap Snapshot) {
	linuxMu.Lock()
	properties := linuxProp
	linuxMu.Unlock()
	if properties == nil {
		return
	}
	status := "Stopped"
	switch snap.Status {
	case StatusPlaying:
		status = "Playing"
	case StatusPaused:
		status = "Paused"
	}
	meta := map[string]dbus.Variant{
		"mpris:trackid": dbus.MakeVariant(dbus.ObjectPath("/uk/co/jdbnet/icetray/track")),
		"xesam:title":   dbus.MakeVariant(snap.Title),
		"xesam:artist":  dbus.MakeVariant([]string{snap.Artist}),
	}
	if snap.ArtPath != "" {
		meta["mpris:artUrl"] = dbus.MakeVariant((&url.URL{Scheme: "file", Path: snap.ArtPath}).String())
	}
	properties.SetMust(mprisPlay, "PlaybackStatus", status)
	properties.SetMust(mprisPlay, "Metadata", meta)
	properties.SetMust(mprisPlay, "CanGoNext", snap.CanSkip)
	properties.SetMust(mprisPlay, "CanGoPrevious", snap.CanSkip)
}

func SetWindowHandle(uintptr) {}

func Close() {
	linuxMu.Lock()
	defer linuxMu.Unlock()
	if linuxConn != nil {
		_ = linuxConn.Close()
		linuxConn = nil
		linuxProp = nil
	}
}
