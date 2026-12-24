package assets

import _ "embed"

//go:embed icon.png
var Icon []byte

//go:embed icon.ico
var IconICO []byte

// DemoStation is the artwork for the demo station: the GoStream logo.
//
//go:embed demo-station.png
var DemoStation []byte
