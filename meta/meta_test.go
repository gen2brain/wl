package meta_test

import (
	"testing"

	"github.com/tesselslate/wl/internal/protocol"
	"github.com/tesselslate/wl/meta"
)

func TestWaylandXml(t *testing.T) {
	_, err := meta.Parse(protocol.Wayland)
	if err != nil {
		t.Fatal(err)
	}
}
