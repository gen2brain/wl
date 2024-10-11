package meta_test

import (
	_ "embed"
	"testing"

	"codeberg.org/tesselslate/wl/meta"
)

//go:embed wayland.xml
var waylandXml []byte

func TestWaylandXml(t *testing.T) {
	_, err := meta.Parse(waylandXml)
	if err != nil {
		t.Fatal(err)
	}
}
