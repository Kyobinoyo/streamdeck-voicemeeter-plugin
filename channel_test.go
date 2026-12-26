package main

import (
	"reflect"
	"testing"
)

func TestChannel(t *testing.T) {
	const mute, gain = "Strip[0].Mute", "Strip[0].Gain"
	f := &fake{params: map[string]float32{}}
	var sent []map[string]any
	p := newPlugin(f, func(v any) { sent = append(sent, v.(map[string]any)) })
	ev := func(name, action string, s map[string]any) {
		e := event{Event: name, Action: action, Context: action}
		e.Payload.Settings = s
		p.handle(e)
	}
	last := func(what, event, field string, want any) {
		t.Helper()
		m := sent[len(sent)-1]
		if m["event"] != event || field != "" && m["payload"].(map[string]any)[field] != want {
			t.Fatalf("%s: got %v, want %s %v", what, m, event, want)
		}
	}
	param := func(what, name string, want float32) {
		t.Helper()
		if f.params[name] != want {
			t.Fatalf("%s: %s = %v, want %v", what, name, f.params[name], want)
		}
	}

	ev("keyDown", muteAction, map[string]any{})
	last("no channel", "showAlert", "", nil)
	ev("keyDown", muteAction, map[string]any{"channel": "Command.Shutdown"})
	last("invalid channel", "showAlert", "", nil)

	toggle := map[string]any{"channel": "Strip[0]"}
	ev("willAppear", muteAction, toggle)
	p.poll()
	last("audible", "setState", "state", 0)
	ev("keyDown", muteAction, toggle)
	ev("keyUp", muteAction, toggle)
	param("toggle", mute, 1)
	last("muted", "setState", "state", 1)
	talk := map[string]any{"channel": "Strip[0]", "mode": "talk"}
	ev("keyDown", muteAction, talk)
	param("talk", mute, 0)
	ev("keyUp", muteAction, talk)
	param("talk released", mute, 1)
	ev("keyDown", muteAction, talk)
	ev("willDisappear", muteAction, talk)
	param("talk key disappeared", mute, 1)
	ev("keyDown", muteAction, talk)
	p.releaseAll()
	param("talk on exit", mute, 1)
	ev("keyDown", muteAction, map[string]any{"channel": "Strip[0]", "mode": "off"})
	param("always audible", mute, 0)
	ev("keyDown", muteAction, map[string]any{"channel": "Strip[0]", "mode": "on"})
	param("always mute", mute, 1)

	f.params[gain] = -12.34
	up := map[string]any{"channel": "Strip[0]", "mode": "up", "value": "1.5", "name": "Music"}
	ev("willAppear", gainAction, up)
	last("name until the first value", "setTitle", "title", "Music")
	p.hold = p.hold.AddDate(-1, 0, 0)
	p.poll()
	last("live value", "setTitle", "title", "Music\n-12.3 dB")
	n := len(sent)
	p.poll()
	if len(sent) != n {
		t.Fatal("unchanged value sent again")
	}
	ev("keyDown", gainAction, up)
	param("up", gain, -10.8)
	last("up", "setTitle", "title", "Music\n-10.8 dB")
	ev("keyDown", gainAction, map[string]any{"channel": "Strip[0]", "mode": "down", "value": ""})
	param("down by default step", gain, -13.8)
	ev("keyDown", gainAction, map[string]any{"channel": "Strip[0]", "mode": "set", "value": "99"})
	param("upper limit", gain, 12)
	ev("keyDown", gainAction, map[string]any{"channel": "Strip[0]", "mode": "set", "value": ""})
	param("set default", gain, 0)
	last("zero", "setTitle", "title", "Music\n0 dB")

	ev("sendToPlugin", gainAction, nil)
	last("channels", "sendToPropertyInspector", "", nil)
	f.down = true
	ev("keyDown", gainAction, up)
	last("VoiceMeeter missing", "showAlert", "", nil)
}

func TestGainImage(t *testing.T) {
	up, down, set := gainImage(nil), gainImage("down"), gainImage("set")
	if up != gainImage("up") || up == down || down == set || set == up {
		t.Error("each mode needs its own icon, louder being the default")
	}
}

func TestChannelList(t *testing.T) {
	got := channelList(2, 1, 1, 1, func(id string) string { return map[string]string{"Strip[2]": "Music"}[id] })
	want := []channel{
		{"Strip[0]", "input", "1", ""}, {"Strip[1]", "input", "2", ""}, {"Strip[2]", "virtual", "1", "Music"},
		{"Bus[0]", "output", "A1", ""}, {"Bus[1]", "output", "B1", ""},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
