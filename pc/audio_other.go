//go:build !windows

package main

import (
	"encoding/binary"
	"fmt"
)

// test stub: reports the level of received audio
type player struct{ n, bytes, peak int }

func outputDevices() []string              { return []string{"test"} }
func openPlayer(int, int) (*player, error) { return &player{}, nil }
func (p *player) Close()                   {}
func (p *player) Write(b []byte) {
	for i := 0; i+1 < len(b); i += 2 {
		v := int(int16(binary.LittleEndian.Uint16(b[i:])))
		p.peak = max(p.peak, v, -v)
	}
	p.n++
	p.bytes += len(b)
	if p.n%50 == 0 {
		fmt.Println("chunks", p.n, "bytes", p.bytes, "peak", p.peak)
	}
}
