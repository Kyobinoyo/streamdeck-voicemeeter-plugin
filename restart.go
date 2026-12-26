package main

import "time"

const (
	restartAction = "dev.kyobinoyo.flameaudio.restart"
	longPress     = 600 * time.Millisecond  // holding time until a long press counts
	restartShown  = 1500 * time.Millisecond // how long a key shows that it triggered the restart
)

// handleRestart serves the "Restart Audio Engine" action. It triggers at
// once, or after a long press if configured. Called with p.mu held.
func (p *plugin) handleRestart(e event) {
	switch e.Event {
	case "willAppear":
		k := &key{button: -1}
		p.keys[e.Context] = k
		p.draw(e.Context, k)
		p.setState(e.Context, 0) // Stream Deck may have saved the "restarting" state
	case "keyDown":
		if e.Payload.IsInMultiAction || e.Payload.Settings["press"] != "long" {
			p.restart(e.Context)
			return
		}
		p.cancelPress(e.Context)
		var t *time.Timer
		t = time.AfterFunc(longPress, func() {
			p.mu.Lock()
			defer p.mu.Unlock()
			if p.pressed[e.Context] == t { // not released in the meantime
				delete(p.pressed, e.Context)
				p.restart(e.Context)
			}
		})
		p.pressed[e.Context] = t
	case "keyUp":
		p.cancelPress(e.Context)
	case "willDisappear":
		p.cancelPress(e.Context)
		delete(p.keys, e.Context)
	}
}

func (p *plugin) cancelPress(ctx string) {
	if t := p.pressed[ctx]; t != nil {
		t.Stop()
		delete(p.pressed, ctx)
	}
}

func (p *plugin) restart(ctx string) {
	if !p.vm.setParam("Command.Restart", 1) {
		p.alert(ctx, "audio engine restart failed, VoiceMeeter not reachable")
		return
	}
	p.setState(ctx, 1)
	time.AfterFunc(restartShown, func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.setState(ctx, 0)
	})
}
