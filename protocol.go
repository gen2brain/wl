package wl

//go:generate go run ./cmd/scanner -ignore wl_display -namespace wl -out protocol_gen.go internal/protocol/wayland.xml
