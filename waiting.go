package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"time"
)

// waitDelay keeps short dropouts, such as an audio engine restart, off the keys.
const waitDelay = 1500 * time.Millisecond

// macroAppInterval limits how often the process list is searched for the MacroButtons app.
const macroAppInterval = time.Second

// presence tracks whether a program is running.
type presence struct {
	missing bool
	seen    time.Time // when it was last seen running
}

// update returns whether missing has changed.
func (a *presence) update(running bool, now time.Time) bool {
	if running {
		a.seen = now
	}
	missing := !running && (a.missing || now.Sub(a.seen) >= waitDelay)
	changed := missing != a.missing
	a.missing = missing
	return changed
}

//go:embed dev.kyobinoyo.flameaudio.sdPlugin/imgs/gain-up.svg
//go:embed dev.kyobinoyo.flameaudio.sdPlugin/imgs/gain-down.svg
//go:embed dev.kyobinoyo.flameaudio.sdPlugin/imgs/gain-set.svg
//go:embed dev.kyobinoyo.flameaudio.sdPlugin/imgs/waiting.svg
var images embed.FS

// imageURI returns an embedded icon as data URI.
func imageURI(name string) string {
	b, err := images.ReadFile("dev.kyobinoyo.flameaudio.sdPlugin/imgs/" + name + ".svg")
	if err != nil {
		panic(err) // embedded at build time
	}
	return "data:image/svg+xml;charset=utf8," + url.PathEscape(string(b))
}

// waitTitle returns the format of the text for keys that wait for a program. info
// is the registration info of the Stream Deck app, which contains its language.
func waitTitle(info string) string {
	var i struct {
		Application struct {
			Language string `json:"language"`
		} `json:"application"`
	}
	if json.Unmarshal([]byte(info), &i) == nil && i.Application.Language == "de" {
		return "Warte\nauf %s"
	}
	return "Waiting\nfor %s"
}

// checkRunning switches keys to the waiting display while the program they need
// is not running, and back again. Called with p.mu held.
func (p *plugin) checkRunning() {
	now := time.Now()
	if len(p.keys) == 0 && !p.vmApp.missing {
		p.vmApp.seen = now // no need to connect without keys
		return
	}
	changed := p.vmApp.update(p.vm.running(), now)
	if changed {
		log.Printf("VoiceMeeter missing: %v", p.vmApp.missing)
	}
	if !p.vmApp.missing && now.After(p.macroAppCheck) && p.hasMacroKey() {
		p.macroAppCheck = now.Add(macroAppInterval)
		if p.macroApp.update(p.vm.macroAppRunning(), now) {
			changed = true
			log.Printf("MacroButtons missing: %v", p.macroApp.missing)
		}
	}
	if !changed {
		return
	}
	for ctx, k := range p.keys {
		p.draw(ctx, k)
	}
}

func (p *plugin) hasMacroKey() bool {
	for _, k := range p.keys {
		if k.macro {
			return true
		}
	}
	return false
}

// waitingFor returns the short name of the program that a key is waiting for, or "".
func (p *plugin) waitingFor(k *key) string {
	switch {
	case p.vmApp.missing:
		return "VM"
	case p.macroApp.missing && k.macro:
		return "MB"
	}
	return ""
}

// draw sends the image and the titles of a key. Images and titles that the user
// set in the Stream Deck app take precedence and are never changed by this.
func (p *plugin) draw(ctx string, k *key) {
	image, titles := k.image, k.titles
	if app := p.waitingFor(k); app != "" {
		title := fmt.Sprintf(p.waitTitle, app)
		image, titles = imageURI("waiting"), [2]string{title, title}
	}
	payload := map[string]any{"target": 0}
	if image != "" { // otherwise back to the image of the manifest
		payload["image"] = image
	}
	p.send(map[string]any{"event": "setImage", "context": ctx, "payload": payload})
	p.sendTitle(ctx, 0, titles[0])
	if !k.gain { // gain keys have a single state
		p.sendTitle(ctx, 1, titles[1])
	}
}
