package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

var (
	winmm     = syscall.NewLazyDLL("winmm.dll")
	getNum    = winmm.NewProc("waveOutGetNumDevs")
	getCaps   = winmm.NewProc("waveOutGetDevCapsW")
	waveOpen  = winmm.NewProc("waveOutOpen")
	prepare   = winmm.NewProc("waveOutPrepareHeader")
	unprepare = winmm.NewProc("waveOutUnprepareHeader")
	waveWrite = winmm.NewProc("waveOutWrite")
	waveReset = winmm.NewProc("waveOutReset")
	waveClose = winmm.NewProc("waveOutClose")
	kernel32  = syscall.NewLazyDLL("kernel32.dll")
	valloc    = kernel32.NewProc("VirtualAlloc")
	vfree     = kernel32.NewProc("VirtualFree")
)

type waveCaps struct {
	Mid, Pid      uint16
	Version       uint32
	Name          [32]uint16
	Formats       uint32
	Channels, Res uint16
	Support       uint32
}

type waveFormat struct {
	Tag, Channels     uint16
	Rate, BytesPerSec uint32
	Align, Bits, Size uint16
}

type waveHdr struct {
	Data           uintptr
	Length, Record uint32
	User           uintptr
	Flags, Loops   uint32
	Next, Reserved uintptr
}

const (
	nBuf    = 12
	bufSize = 8192
	inQueue = 0x10
)

func outputDevices() (out []string) {
	n, _, _ := getNum.Call()
	for i := uintptr(0); i < n; i++ {
		var c waveCaps
		getCaps.Call(i, uintptr(unsafe.Pointer(&c)), unsafe.Sizeof(c))
		out = append(out, syscall.UTF16ToString(c.Name[:]))
	}
	return
}

// Headers and sample data live outside the Go heap because Windows keeps pointers to them.
type memory struct {
	Hdr  [nBuf]waveHdr
	Data [nBuf][bufSize]byte
}

type player struct {
	h    uintptr
	base uintptr
	m    *memory
}

func openPlayer(dev, rate int) (*player, error) {
	f := waveFormat{Tag: 1, Channels: 1, Rate: uint32(rate), BytesPerSec: uint32(rate * 2), Align: 2, Bits: 16}
	p := &player{}
	if r, _, _ := waveOpen.Call(uintptr(unsafe.Pointer(&p.h)), uintptr(dev), uintptr(unsafe.Pointer(&f)), 0, 0, 0); r != 0 {
		return nil, fmt.Errorf("waveOutOpen failed (code %d)", r)
	}
	base, _, err := valloc.Call(0, unsafe.Sizeof(memory{}), 0x3000, 0x04)
	if base == 0 {
		waveClose.Call(p.h)
		return nil, err
	}
	p.base = base
	p.m = *(**memory)(unsafe.Pointer(&p.base))
	for i := range p.m.Hdr {
		h := &p.m.Hdr[i]
		h.Data = uintptr(unsafe.Pointer(&p.m.Data[i]))
		h.Length = bufSize
		if r, _, _ := prepare.Call(p.h, uintptr(unsafe.Pointer(h)), unsafe.Sizeof(*h)); r != 0 {
			p.Close()
			return nil, fmt.Errorf("waveOutPrepareHeader failed (code %d)", r)
		}
	}
	return p, nil
}

// Write queues one chunk. If every buffer is still queued the chunk is dropped,
// which stops delay from growing.
func (p *player) Write(b []byte) {
	if len(b) == 0 || len(b) > bufSize {
		return
	}
	for i := range p.m.Hdr {
		h := &p.m.Hdr[i]
		if h.Flags&inQueue == 0 {
			copy(p.m.Data[i][:], b)
			h.Length = uint32(len(b))
			waveWrite.Call(p.h, uintptr(unsafe.Pointer(h)), unsafe.Sizeof(*h))
			return
		}
	}
}

func (p *player) Close() {
	waveReset.Call(p.h)
	for i := range p.m.Hdr {
		unprepare.Call(p.h, uintptr(unsafe.Pointer(&p.m.Hdr[i])), unsafe.Sizeof(p.m.Hdr[i]))
	}
	waveClose.Call(p.h)
	vfree.Call(p.base, 0, 0x8000)
}
