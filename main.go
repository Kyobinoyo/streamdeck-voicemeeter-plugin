// Stream Deck plugin: controls VoiceMeeter MacroButtons, mute and gain, shows their
// real state and restarts the audio engine.
// Deliberately never sends showOk (no green check mark); failures still send showAlert.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const pulse = 100 * time.Millisecond // press duration of a push button in a multi action

// remote is the part of the VoiceMeeter Remote API that is needed here.
type remote interface {
	get(button int) (on bool, ok bool)
	set(button int, on bool) bool
	getParam(name string) (v float32, ok bool)
	setParam(name string, v float32) bool
	running() bool         // whether VoiceMeeter itself is running
	macroAppRunning() bool // whether the MacroButtons app is running
	macros() []macro       // configured buttons, empty if the configuration is unreadable
	channels() []channel   // strips and buses, empty if VoiceMeeter is not running
	close()
}

type event struct {
	Event   string `json:"event"`
	Action  string `json:"action"`
	Context string `json:"context"`
	Payload struct {
		Settings         map[string]any `json:"settings"`
		IsInMultiAction  bool           `json:"isInMultiAction"`
		UserDesiredState int            `json:"userDesiredState"`
	} `json:"payload"`
}

type key struct {
	macro  bool      // key of the MacroButton action
	button int       // MacroButton, -1 = not configured
	param  string    // VoiceMeeter parameter of a mute or gain key
	gain   bool      // shows the value as title instead of a state
	name   string    // gain only: text above the value
	shown  int       // state last sent to the Stream Deck, -1 = none yet
	image  string    // default image as data URI, "" = image of the manifest
	titles [2]string // titles while VoiceMeeter is running, per state
}

type plugin struct {
	mu   sync.Mutex
	vm   remote
	keys map[string]*key
	held map[string]int // push buttons currently pressed, by key context
	hold time.Time      // ignore polled values until then, the API lags briefly after a set
	send func(any)      // always called with mu held

	pressed map[string]*time.Timer // restart keys waiting for a long press, by key context
	talking map[string]string      // parameters of held push-to-talk keys, by key context

	vmApp, macroApp presence  // VoiceMeeter and its MacroButtons app
	macroAppCheck   time.Time // next search for the MacroButtons app
	waitTitle       string    // format with the name of the missing program
}

func newPlugin(vm remote, send func(any)) *plugin {
	return &plugin{
		vm: vm, send: send, keys: map[string]*key{}, held: map[string]int{},
		pressed: map[string]*time.Timer{}, talking: map[string]string{},
		vmApp: presence{seen: time.Now()}, macroApp: presence{seen: time.Now()}, waitTitle: waitTitle(""),
	}
}

// buttonID returns the configured MacroButton, or -1 without a valid number.
func buttonID(s map[string]any) int {
	switch v := s["buttonId"].(type) {
	case string:
		if n, err := strconv.Atoi(v); err == nil && n >= 0 && n < 80 {
			return n
		}
	case float64:
		if v >= 0 && v < 80 {
			return int(v)
		}
	}
	return -1
}

func (p *plugin) show(ctx string, k *key, on bool) {
	s := 0
	if on {
		s = 1
	}
	if k.shown != s {
		k.shown = s
		p.setState(ctx, s)
	}
}

func (p *plugin) setState(ctx string, state int) {
	p.send(map[string]any{"event": "setState", "context": ctx, "payload": map[string]any{"state": state}})
}

func (p *plugin) holdPolling() { p.hold = time.Now().Add(400 * time.Millisecond) }

// showAll updates every visible key of a button right after it was switched.
func (p *plugin) showAll(button int, on bool) {
	p.holdPolling()
	for ctx, k := range p.keys {
		if k.button == button {
			p.show(ctx, k, on)
		}
	}
}

// stateNames returns the configured names per state.
func stateNames(s map[string]any) (names [2]string) {
	names[0], _ = s["nameOff"].(string)
	names[1], _ = s["nameOn"].(string)
	return
}

// setTitle changes the title of a key with a single state.
func (p *plugin) setTitle(ctx string, k *key, title string) {
	if title == k.titles[0] {
		return
	}
	k.titles[0] = title
	if p.waitingFor(k) == "" {
		p.sendTitle(ctx, 0, title)
	}
}

// sendTitle sends a title. An empty one resets it.
func (p *plugin) sendTitle(ctx string, state int, title string) {
	payload := map[string]any{"state": state, "target": 0}
	if title != "" {
		payload["title"] = title
	}
	p.send(map[string]any{"event": "setTitle", "context": ctx, "payload": payload})
}

func (p *plugin) sendToInspector(e event, payload map[string]any) {
	p.send(map[string]any{
		"event": "sendToPropertyInspector", "action": e.Action, "context": e.Context, "payload": payload,
	})
}

func (p *plugin) alertButton(ctx string, button int) {
	p.alert(ctx, fmt.Sprintf("button %d: not configured or VoiceMeeter not reachable", button))
}

func (p *plugin) alert(ctx, reason string) {
	log.Print(reason)
	p.send(map[string]any{"event": "showAlert", "context": ctx})
}

// release lets go of the push button held by a key, if any.
func (p *plugin) release(ctx string) {
	b, ok := p.held[ctx]
	if !ok {
		return
	}
	delete(p.held, ctx)
	if !p.vm.set(b, false) {
		p.alertButton(ctx, b)
		return
	}
	p.showAll(b, false)
}

func (p *plugin) releaseAll() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for ctx := range p.held {
		p.release(ctx)
	}
	for ctx := range p.talking {
		p.releaseTalk(ctx)
	}
}

func (p *plugin) push(e event, b int) {
	if !p.vm.set(b, true) {
		p.alertButton(e.Context, b)
		return
	}
	p.held[e.Context] = b
	p.showAll(b, true)
	if e.Payload.IsInMultiAction {
		time.Sleep(pulse)
		p.release(e.Context)
	}
}

func (p *plugin) poll() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.checkRunning()
	if p.vmApp.missing || time.Now().Before(p.hold) {
		return
	}
	for ctx, k := range p.keys {
		if k.param != "" {
			if v, ok := p.vm.getParam(k.param); ok {
				p.showParam(ctx, k, v)
			}
			continue
		}
		if k.button < 0 || p.macroApp.missing {
			continue
		}
		if on, ok := p.vm.get(k.button); ok {
			p.show(ctx, k, on)
		}
	}
}

func (p *plugin) handle(e event) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch e.Action {
	case restartAction:
		p.handleRestart(e)
		return
	case muteAction, gainAction:
		p.handleChannel(e)
		return
	}
	switch e.Event {
	case "willAppear", "didReceiveSettings":
		p.release(e.Context) // the number may have changed while held
		k := &key{macro: true, button: buttonID(e.Payload.Settings), shown: -1, titles: stateNames(e.Payload.Settings)}
		p.keys[e.Context] = k
		p.draw(e.Context, k)
	case "willDisappear":
		p.release(e.Context)
		delete(p.keys, e.Context)
	case "sendToPlugin": // the property inspector opened and asks for the configured buttons
		p.sendToInspector(e, map[string]any{"macros": p.vm.macros()})
	case "keyUp":
		p.release(e.Context)
	case "keyDown":
		b := buttonID(e.Payload.Settings)
		if b < 0 {
			p.alertButton(e.Context, b)
			return
		}
		if p.macroApp.missing {
			p.alert(e.Context, "the MacroButtons app is not running")
			return
		}
		if e.Payload.Settings["mode"] == "push" {
			p.push(e, b)
			return
		}
		on, ok := p.vm.get(b)
		if ok {
			on = !on
			if e.Payload.IsInMultiAction {
				on = e.Payload.UserDesiredState == 1
			}
			ok = p.vm.set(b, on)
		}
		if !ok {
			p.alertButton(e.Context, b)
			return
		}
		p.showAll(b, on)
	}
}

func run(port, uuid, register, info string, vm remote) error {
	c, _, err := websocket.DefaultDialer.Dial("ws://127.0.0.1:"+port, nil)
	if err != nil {
		return err
	}
	defer c.Close()
	p := newPlugin(vm, func(v any) {
		if err := c.WriteJSON(v); err != nil {
			log.Print(err)
		}
	})
	p.waitTitle = waitTitle(info)
	defer p.releaseAll() // never leave a push button or push-to-talk key pressed
	p.mu.Lock()
	p.send(map[string]any{"event": register, "uuid": uuid})
	p.mu.Unlock()
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		t := time.NewTicker(200 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				p.poll()
			case <-stop:
				return
			}
		}
	}()
	for {
		_, msg, err := c.ReadMessage()
		if err != nil {
			return nil // Stream Deck closed the connection: normal exit
		}
		var e event
		if json.Unmarshal(msg, &e) == nil {
			p.handle(e)
		}
	}
}

func main() {
	port := flag.String("port", "", "")
	uuid := flag.String("pluginUUID", "", "")
	register := flag.String("registerEvent", "", "")
	info := flag.String("info", "", "")
	flag.Parse()
	if f, err := os.Create("plugin.log"); err == nil {
		log.SetOutput(f)
	}
	vm := newRemote()
	defer vm.close()
	if err := run(*port, *uuid, *register, *info, vm); err != nil {
		log.Print(err)
	}
}
