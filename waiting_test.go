package main

import (
	"testing"
	"time"
)

func TestWaiting(t *testing.T) {
	f := &fake{params: map[string]float32{"Strip[0].Gain": -6}}
	shown := map[string]map[string]any{} // last message per key, event and state
	n := 0
	p := newPlugin(f, func(v any) {
		n++
		m := v.(map[string]any)
		pl, _ := m["payload"].(map[string]any)
		id := m["context"].(string) + " " + m["event"].(string)
		if m["event"] == "setTitle" && pl["state"] == 1 {
			id += " 1"
		}
		shown[id] = pl
	})
	want := func(what, id, field string, value any) {
		t.Helper()
		if shown[id][field] != value {
			t.Fatalf("%s: %s = %v, want %v", what, id, shown[id][field], value)
		}
	}
	appear := func(action string, s map[string]any) {
		e := event{Event: "willAppear", Action: action, Context: action}
		e.Payload.Settings = s
		p.handle(e)
	}
	const macroAction = "macro"
	macroKey := map[string]any{"buttonId": "5", "nameOff": "Off", "nameOn": "On"}
	appear(macroAction, macroKey)
	appear(gainAction, map[string]any{"channel": "Strip[0]", "mode": "down", "name": "Mic"})
	appear(restartAction, nil)
	normal := func(what string) {
		t.Helper()
		want(what, "macro setTitle", "title", "Off")
		want(what, "macro setTitle 1", "title", "On")
		want(what, "macro setImage", "image", nil)
		want(what, gainAction+" setTitle", "title", "Mic\n-6 dB")
		want(what, gainAction+" setImage", "image", gainImage("down"))
		want(what, restartAction+" setTitle", "title", nil)
		want(what, restartAction+" setImage", "image", nil)
	}
	p.poll()
	normal("running")

	f.down = true
	n = 0
	p.poll()
	if n != 0 {
		t.Fatal("short dropout must not change the keys")
	}
	p.vmApp.seen = p.vmApp.seen.Add(-waitDelay - time.Millisecond)
	p.poll()
	for _, id := range []string{"macro setTitle", "macro setTitle 1", gainAction + " setTitle", restartAction + " setTitle", restartAction + " setTitle 1"} {
		want("waiting", id, "title", "Waiting\nfor VM")
	}
	want("waiting", "macro setImage", "image", imageURI("waiting"))
	if shown[gainAction+" setTitle 1"] != nil {
		t.Fatal("gain keys have a single state")
	}
	n = 0
	p.poll()
	if n != 0 {
		t.Fatal("waiting display sent again")
	}
	macroKey["nameOff"] = "Off"
	appear(macroAction, macroKey)
	want("key appears while waiting", "macro setTitle", "title", "Waiting\nfor VM")

	f.down = false
	p.poll()
	normal("running again")

	// Only MacroButton keys need the MacroButtons app.
	missingMacroApp := func() {
		p.macroAppCheck = time.Time{}
		p.macroApp.seen = p.macroApp.seen.Add(-waitDelay - time.Millisecond)
		p.poll()
	}
	f.macroDown = true
	missingMacroApp()
	want("no MacroButtons", "macro setTitle", "title", "Waiting\nfor MB")
	want("no MacroButtons", "macro setTitle 1", "title", "Waiting\nfor MB")
	want("no MacroButtons", gainAction+" setTitle", "title", "Mic\n-6 dB")
	want("no MacroButtons", restartAction+" setTitle", "title", nil)
	press := event{Event: "keyDown", Action: macroAction, Context: macroAction}
	press.Payload.Settings = macroKey
	p.handle(press)
	if _, alerted := shown["macro showAlert"]; !alerted || f.sets != 0 {
		t.Fatal("pressing without the MacroButtons app must only show the warning")
	}
	f.down = true
	p.vmApp.seen = p.vmApp.seen.Add(-waitDelay - time.Millisecond)
	p.poll()
	want("both missing", "macro setTitle", "title", "Waiting\nfor VM")
	f.down = false
	p.poll()
	want("VoiceMeeter back", "macro setTitle", "title", "Waiting\nfor MB")
	want("VoiceMeeter back", gainAction+" setTitle", "title", "Mic\n-6 dB")
	f.macroDown = false
	p.macroAppCheck = time.Time{}
	p.poll()
	normal("MacroButtons back")

	// A key that was hidden while VoiceMeeter came back is redrawn.
	f.down = true
	p.vmApp.seen = p.vmApp.seen.Add(-waitDelay - time.Millisecond)
	p.poll()
	for ctx := range p.keys {
		p.handle(event{Event: "willDisappear", Action: ctx, Context: ctx})
	}
	f.down = false
	p.poll()
	appear(restartAction, nil)
	want("reappeared", restartAction+" setTitle", "title", nil)
	want("reappeared", restartAction+" setImage", "image", nil)
}

func TestWaitTitle(t *testing.T) {
	for info, want := range map[string]string{
		`{"application":{"language":"de"}}`: "Warte\nauf %s",
		`{"application":{"language":"fr"}}`: "Waiting\nfor %s",
		"":                                  "Waiting\nfor %s",
	} {
		if got := waitTitle(info); got != want {
			t.Errorf("%s: got %q, want %q", info, got, want)
		}
	}
}
