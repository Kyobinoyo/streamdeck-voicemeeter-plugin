package main

import (
	"testing"
	"time"
)

func TestRestart(t *testing.T) {
	f := &fake{}
	var sent []map[string]any
	p := newPlugin(f, func(v any) { sent = append(sent, v.(map[string]any)) })
	ev := func(name, press string, multi bool) {
		e := event{Event: name, Action: restartAction, Context: "r"}
		e.Payload.Settings = map[string]any{"press": press}
		e.Payload.IsInMultiAction = multi
		p.handle(e)
	}
	check := func(what string, restarts int, last string, state int) {
		t.Helper()
		p.mu.Lock()
		defer p.mu.Unlock()
		m := sent[len(sent)-1]
		if f.sets != restarts || m["event"] != last {
			t.Fatalf("%s: sets=%d sent=%v", what, f.sets, sent)
		}
		if last == "setState" && m["payload"].(map[string]any)["state"] != state {
			t.Fatalf("%s: got %v, want state %d", what, m, state)
		}
	}
	ev("willAppear", "", false)
	check("appear", 0, "setState", 0)
	ev("keyDown", "long", false)
	ev("keyUp", "", false)
	time.Sleep(longPress + 100*time.Millisecond)
	check("short press on a long press key", 0, "setState", 0)
	ev("keyDown", "long", false)
	time.Sleep(longPress + 100*time.Millisecond)
	check("long press", 1, "setState", 1)
	ev("keyUp", "", false)
	time.Sleep(restartShown)
	check("back to normal", 1, "setState", 0)
	ev("keyDown", "long", false)
	ev("willDisappear", "", false)
	time.Sleep(longPress + 100*time.Millisecond)
	check("page changed while holding", 1, "setState", 0)
	ev("keyDown", "", false)
	check("short press", 2, "setState", 1)
	ev("keyDown", "long", true)
	check("multi action", 3, "setState", 1)
	f.Lock()
	f.down = true
	f.Unlock()
	ev("keyDown", "", false)
	check("VoiceMeeter missing", 4, "showAlert", 0)
}
