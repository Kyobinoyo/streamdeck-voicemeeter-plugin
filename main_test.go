package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

type fake struct {
	sync.Mutex
	on, down  bool
	macroDown bool // the MacroButtons app is not running
	sets      int
	params    map[string]float32
}

func (f *fake) get(int) (bool, bool) { f.Lock(); defer f.Unlock(); return f.on, !f.down }
func (f *fake) set(_ int, on bool) bool {
	f.Lock()
	defer f.Unlock()
	f.on = on
	f.sets++
	return !f.down
}
func (f *fake) getParam(name string) (float32, bool) {
	f.Lock()
	defer f.Unlock()
	return f.params[name], !f.down
}
func (f *fake) setParam(name string, v float32) bool {
	f.Lock()
	defer f.Unlock()
	if f.params == nil {
		f.params = map[string]float32{}
	}
	f.params[name] = v
	f.sets++
	return !f.down
}
func (f *fake) channels() []channel   { return []channel{{"Strip[0]", "input", "1", ""}} }
func (f *fake) running() bool         { f.Lock(); defer f.Unlock(); return !f.down }
func (f *fake) macroAppRunning() bool { f.Lock(); defer f.Unlock(); return !f.macroDown }
func (f *fake) macros() []macro       { return []macro{{5, "Example", "push"}} }
func (f *fake) close()                {}

func TestMacro(t *testing.T) {
	f := &fake{}
	var sent []map[string]any
	p := newPlugin(f, func(v any) { sent = append(sent, v.(map[string]any)) })
	ev := func(name string, multi bool, settings map[string]any) {
		e := event{Event: name, Context: "m"}
		e.Payload.Settings = settings
		e.Payload.IsInMultiAction = multi
		p.handle(e)
	}
	check := func(what string, on bool, sets int, last string) {
		t.Helper()
		if f.on != on || f.sets != sets || len(sent) == 0 || sent[len(sent)-1]["event"] != last {
			t.Fatalf("%s: on=%v sets=%d sent=%v", what, f.on, f.sets, sent)
		}
	}

	none := map[string]any{"mode": "push"}
	ev("willAppear", false, none)
	n := len(sent)
	p.poll()
	if len(sent) != n {
		t.Fatalf("unconfigured key sent %v", sent[n:])
	}
	ev("keyDown", false, none)
	ev("keyUp", false, none)
	check("missing number", false, 0, "showAlert")

	toggle := map[string]any{"buttonId": "5", "mode": "toggle", "nameOff": "Off", "nameOn": "On"}
	ev("didReceiveSettings", false, toggle)
	check("titles", false, 0, "setTitle")
	if n := len(sent); sent[n-2]["payload"].(map[string]any)["title"] != "Off" || sent[n-1]["payload"].(map[string]any)["title"] != "On" {
		t.Fatal(sent)
	}
	ev("keyDown", false, toggle)
	ev("keyUp", false, toggle)
	check("toggle on", true, 1, "setState")
	ev("keyDown", false, toggle)
	ev("keyUp", false, toggle)
	check("toggle off", false, 2, "setState")

	push := map[string]any{"buttonId": "5", "mode": "push"}
	ev("didReceiveSettings", false, push)
	if _, has := sent[len(sent)-1]["payload"].(map[string]any)["title"]; has {
		t.Fatal("emptied name must reset the title")
	}
	ev("keyDown", false, push)
	check("push down", true, 3, "setState")
	ev("keyUp", false, push)
	check("push up", false, 4, "setState")
	ev("keyDown", true, push)
	check("multi action", false, 6, "setState")
	ev("keyUp", true, push)
	check("multi action up", false, 6, "setState")
	ev("keyDown", false, push)
	ev("willDisappear", false, push)
	check("release on disappear", false, 8, "setState")
	ev("willAppear", false, push)
	ev("keyDown", false, push)
	p.releaseAll()
	check("release on exit", false, 10, "setState")

	ev("sendToPlugin", false, nil)
	check("macros", false, 10, "sendToPropertyInspector")
}

func TestPlugin(t *testing.T) {
	msgs := make(chan map[string]any, 50)
	conn := make(chan *websocket.Conn, 1)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, _ := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		conn <- c
		for {
			_, b, err := c.ReadMessage()
			if err != nil {
				return
			}
			var m map[string]any
			json.Unmarshal(b, &m)
			msgs <- m
		}
	}))
	defer s.Close()
	f := &fake{}
	done := make(chan error, 1)
	go func() { done <- run(s.URL[strings.LastIndex(s.URL, ":")+1:], "U", "registerPlugin", "", f) }()
	c := <-conn
	want := func(ev string, state int) {
		t.Helper()
		select {
		case m := <-msgs:
			if m["event"] != ev {
				t.Fatalf("got %v, want %s", m, ev)
			}
			if state >= 0 && int(m["payload"].(map[string]any)["state"].(float64)) != state {
				t.Fatalf("got %v, want state %d", m, state)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("timeout waiting for %s %d", ev, state)
		}
	}
	ev := func(name string) {
		c.WriteMessage(1, []byte(`{"event":"`+name+`","context":"k","payload":{"settings":{"buttonId":"5"}}}`))
	}
	want("registerPlugin", -1)
	ev("willAppear")
	want("setImage", -1)
	want("setTitle", -1)
	want("setTitle", -1)
	want("setState", 0)
	ev("keyDown")
	want("setState", 1)
	ev("keyDown")
	want("setState", 0)
	time.Sleep(500 * time.Millisecond)
	f.Lock()
	f.on = true
	f.Unlock() // changed elsewhere, e.g. in VoiceMeeter itself
	want("setState", 1)
	f.Lock()
	f.down = true
	f.Unlock()
	ev("keyDown")
	want("showAlert", -1)
	time.Sleep(500 * time.Millisecond)
	if len(msgs) != 0 {
		t.Fatalf("unexpected message %v", <-msgs)
	}
	if f.sets != 2 {
		t.Fatal(f.sets)
	}
	c.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
