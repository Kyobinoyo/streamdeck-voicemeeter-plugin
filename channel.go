package main

import (
	"embed"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
)

const (
	muteAction = "dev.kyobinoyo.flameaudio.mute"
	gainAction = "dev.kyobinoyo.flameaudio.gain"
	minGain    = -60
	maxGain    = 12
)

// channel is one strip or bus, as shown in the property inspector.
type channel struct {
	ID     string `json:"id"`     // e.g. "Strip[0]"
	Kind   string `json:"kind"`   // "input", "virtual" or "output"
	Number string `json:"number"` // e.g. "1", or "A1" for outputs
	Label  string `json:"label"`  // given by the user in VoiceMeeter
}

var channelRe = regexp.MustCompile(`^(Strip|Bus)\[[0-7]\]$`)

//go:embed dev.kyobinoyo.flameaudio.sdPlugin/imgs/gain-up.svg
//go:embed dev.kyobinoyo.flameaudio.sdPlugin/imgs/gain-down.svg
//go:embed dev.kyobinoyo.flameaudio.sdPlugin/imgs/gain-set.svg
var gainImages embed.FS

// gainImage returns the default icon of a gain key as data URI.
func gainImage(mode any) string {
	name := "gain-up"
	if mode == "down" || mode == "set" {
		name = fmt.Sprintf("gain-%s", mode)
	}
	b, err := gainImages.ReadFile("dev.kyobinoyo.flameaudio.sdPlugin/imgs/" + name + ".svg")
	if err != nil {
		panic(err) // embedded at build time
	}
	return "data:image/svg+xml;charset=utf8," + url.PathEscape(string(b))
}

// handleChannel serves the mute and gain actions. Called with p.mu held.
func (p *plugin) handleChannel(e event) {
	s := e.Payload.Settings
	switch e.Event {
	case "willAppear", "didReceiveSettings":
		p.releaseTalk(e.Context) // the channel may have changed while held
		k := &key{button: -1, param: paramName(e.Action, s), gain: e.Action == gainAction, shown: -1}
		if old := p.keys[e.Context]; old != nil {
			k.titles = old.titles
		}
		p.keys[e.Context] = k
		if k.gain {
			k.name, _ = s["name"].(string)
			// An icon chosen by the user in the Stream Deck app takes precedence.
			p.send(map[string]any{
				"event": "setImage", "context": e.Context,
				"payload": map[string]any{"image": gainImage(s["mode"]), "target": 0},
			})
			if k.param == "" {
				p.setTitle(e.Context, k, 0, k.name)
			}
		} else {
			p.setTitles(e.Context, k, s)
		}
	case "willDisappear":
		p.releaseTalk(e.Context)
		delete(p.keys, e.Context)
	case "sendToPlugin": // the property inspector opened and asks for the channels
		p.sendToInspector(e, map[string]any{"channels": p.vm.channels()})
	case "keyUp":
		p.releaseTalk(e.Context)
	case "keyDown":
		param := paramName(e.Action, s)
		v, ok := float32(0), false
		if param != "" {
			v, ok = p.vm.getParam(param)
		}
		if !ok {
			p.alert(e.Context, fmt.Sprintf("%q: no channel selected or VoiceMeeter not reachable", param))
			return
		}
		if e.Action == gainAction {
			v = nextGain(v, s)
		} else {
			v = p.nextMute(v, e, param)
		}
		p.setParam(e.Context, param, v)
	}
}

// paramName returns the VoiceMeeter parameter of a key, or "" without a channel.
func paramName(action string, s map[string]any) string {
	c, _ := s["channel"].(string)
	if !channelRe.MatchString(c) {
		return ""
	}
	if action == gainAction {
		return c + ".Gain"
	}
	return c + ".Mute"
}

func nextGain(v float32, s map[string]any) float32 {
	text, _ := s["value"].(string)
	value, err := strconv.ParseFloat(text, 64)
	given := err == nil && !math.IsNaN(value)
	step := 3.0
	if given && value != 0 {
		step = math.Abs(value)
	}
	next := float64(v)
	switch s["mode"] {
	case "set":
		next = 0
		if given {
			next = value
		}
	case "down":
		next -= step
	default:
		next += step
	}
	next = math.Round(next*10) / 10
	return float32(math.Max(minGain, math.Min(maxGain, next)))
}

func (p *plugin) nextMute(v float32, e event, param string) float32 {
	switch e.Payload.Settings["mode"] {
	case "on":
		return 1
	case "off":
		return 0
	case "talk":
		if !e.Payload.IsInMultiAction { // there is no holding in a multi action
			p.talking[e.Context] = param
			return 0
		}
	}
	if e.Payload.IsInMultiAction {
		return float32(e.Payload.UserDesiredState)
	}
	if v != 0 {
		return 0
	}
	return 1
}

// releaseTalk mutes the channel of a released push-to-talk key again, if any.
func (p *plugin) releaseTalk(ctx string) {
	if param, ok := p.talking[ctx]; ok {
		delete(p.talking, ctx)
		p.setParam(ctx, param, 1)
	}
}

// setParam changes a parameter and updates every visible key that shows it.
func (p *plugin) setParam(ctx, param string, v float32) {
	if !p.vm.setParam(param, v) {
		p.alert(ctx, param+": VoiceMeeter not reachable")
		return
	}
	p.holdPolling()
	for c, k := range p.keys {
		if k.param == param {
			p.showParam(c, k, v)
		}
	}
}

func (p *plugin) showParam(ctx string, k *key, v float32) {
	if !k.gain {
		p.show(ctx, k, v != 0)
		return
	}
	title := gainText(v)
	if k.name != "" {
		title = k.name + "\n" + title
	}
	p.setTitle(ctx, k, 0, title)
}

func gainText(v float32) string {
	r := math.Round(float64(v)*10) / 10
	if r == 0 {
		return "0 dB" // not "-0" or "+0"
	}
	return strconv.FormatFloat(r, 'f', -1, 64) + " dB"
}

// channelList lists the strips and buses of a VoiceMeeter edition with the given
// number of physical and virtual strips and buses. label returns the label of a channel.
func channelList(strips, virtualStrips, a, b int, label func(id string) string) []channel {
	list := []channel{}
	add := func(id, kind, number string) {
		list = append(list, channel{id, kind, number, label(id)})
	}
	for i := range strips {
		add(fmt.Sprintf("Strip[%d]", i), "input", strconv.Itoa(i+1))
	}
	for i := range virtualStrips {
		add(fmt.Sprintf("Strip[%d]", strips+i), "virtual", strconv.Itoa(i+1))
	}
	for i := range a {
		add(fmt.Sprintf("Bus[%d]", i), "output", fmt.Sprintf("A%d", i+1))
	}
	for i := range b {
		add(fmt.Sprintf("Bus[%d]", a+i), "output", fmt.Sprintf("B%d", i+1))
	}
	return list
}
