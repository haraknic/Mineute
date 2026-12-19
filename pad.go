package main

import "sync"

// Standard Gamepad API order. Axis Y is positive down. Triggers are analog.
type padState struct {
	Buttons  uint16
	Axes     [4]int16
	Triggers [2]uint8
}
type virtualPad struct {
	mu      sync.Mutex
	update  func(padState)
	destroy func()
}

func (p *virtualPad) send(state padState) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.update != nil {
		p.update(state)
	}
}
func (p *virtualPad) close() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.update != nil {
		p.update(padState{})
		p.destroy()
		p.update = nil
	}
}
func (p padState) xboxButtons() uint16 {
	var result uint16
	for i, bit := range [...]uint16{0x1000, 0x2000, 0x4000, 0x8000, 256, 512, 0, 0, 32, 16, 64, 128, 1, 2, 4, 8} {
		if p.Buttons&(1<<i) != 0 {
			result |= bit
		}
	}
	return result
}
