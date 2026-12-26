package main

import (
	"embed"
	"encoding/json"
	"log"
	"net/url"
	"time"
)

// waitDelay keeps short dropouts, such as an audio engine restart, off the keys.
const waitDelay = 1500 * time.Millisecond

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

// waitTitle returns the text for keys without VoiceMeeter. info is the
// registration info of the Stream Deck app, which contains its language.
func waitTitle(info string) string {
	var i struct {
		Application struct {
			Language string `json:"language"`
		} `json:"application"`
	}
	if json.Unmarshal([]byte(info), &i) == nil && i.Application.Language == "de" {
		return "Warte\nauf VM"
	}
	return "Waiting\nfor VM"
}

// checkRunning switches all keys to the waiting display while VoiceMeeter is
// not running, and back again. Called with p.mu held.
func (p *plugin) checkRunning() {
	now := time.Now()
	if len(p.keys) == 0 && !p.waiting {
		p.seen = now // no need to connect without keys
		return
	}
	waiting := !p.vm.running()
	if !waiting {
		p.seen = now
	}
	if waiting == p.waiting || waiting && now.Sub(p.seen) < waitDelay {
		return
	}
	p.waiting = waiting
	log.Printf("waiting for VoiceMeeter: %v", waiting)
	for ctx, k := range p.keys {
		p.draw(ctx, k)
	}
}

// draw sends the image and the titles of a key. Images and titles that the user
// set in the Stream Deck app take precedence and are never changed by this.
func (p *plugin) draw(ctx string, k *key) {
	image, titles := k.image, k.titles
	if p.waiting {
		image, titles = imageURI("waiting"), [2]string{p.waitTitle, p.waitTitle}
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
