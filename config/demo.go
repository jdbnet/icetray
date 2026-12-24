package config

import "github.com/jdbnet/icetray/images"

const (
	demoName = "Demo"
	demoURL  = "https://gostream-demo.jdbnet.co.uk/stream"
)

// SeedDemoStation adds the demo station to a brand new library. It does nothing
// once a config exists, so a removed demo stays removed.
func (c *Config) SeedDemoStation(art []byte) error {
	if !c.firstRun {
		return nil
	}
	c.firstRun = false

	stream, err := c.AddStream(demoName, demoURL, "")
	if err != nil {
		return err
	}
	image, err := images.SaveStreamImage(c.ImagesDir(), stream.ID, art)
	if err != nil {
		return err
	}
	return c.SetStreamImage(stream.ID, image)
}
