package main

import (
	"reflect"
	"testing"
)

func TestParseMacros(t *testing.T) {
	const sample = `<?xml version="1.0" encoding="utf-8"?>
<VBAudioVoicemeeterMacroButtonMap>
<MacroButtonConfiguration x0='1' y0='2' dx='3' dy='4' >
	<MacroButton index='6' type='0' color='0' >
		<MB_Name>Müsic &amp; Chat</MB_Name>
		<MB_OnRequest>Strip(0).Mute = 1;</MB_OnRequest>
	</MacroButton>
	<MacroButton index='1' type='1' color='0' >
		<MB_Name>Example</MB_Name>
		<MB_OnRequest></MB_OnRequest>
	</MacroButton>
	<MacroButton index='2' type='0' color='0' >
		<MB_Name></MB_Name>
		<MB_InitRequest></MB_InitRequest>
		<MB_OnRequest></MB_OnRequest>
	</MacroButton>
	<MacroButton index='3' type='9' color='0' >
		<MB_Name></MB_Name>
		<MB_OnRequest>Strip(1).Mute = 1;</MB_OnRequest>
	</MacroButton>
</MacroButtonConfiguration>
</VBAudioVoicemeeterMacroButtonMap>`
	want := []macro{{0, "Example", "toggle"}, {2, "", ""}, {5, "Müsic & Chat", "push"}}
	utf16le := []byte{0xFF, 0xFE}
	latin1 := []byte{}
	for _, r := range sample { // sample only holds characters below U+0100
		utf16le = append(utf16le, byte(r), 0)
		latin1 = append(latin1, byte(r))
	}
	for name, b := range map[string][]byte{"utf-8": []byte(sample), "utf-16": utf16le, "latin-1": latin1} {
		if got := parseMacros(b); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
	if got := parseMacros(nil); len(got) != 0 {
		t.Error(got)
	}
}
