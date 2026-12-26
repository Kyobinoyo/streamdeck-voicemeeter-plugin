# VoiceMeeter Deck

[![Build](https://img.shields.io/github/actions/workflow/status/Kyobinoyo/streamdeck-voicemeeter-plugin/build.yml?branch=main&label=build)](https://github.com/Kyobinoyo/streamdeck-voicemeeter-plugin/actions/workflows/build.yml)
[![Release](https://img.shields.io/github/v/release/Kyobinoyo/streamdeck-voicemeeter-plugin?label=release&color=8264b4)](https://github.com/Kyobinoyo/streamdeck-voicemeeter-plugin/releases/latest)
[![License: MIT](https://img.shields.io/badge/license-MIT-8264b4)](LICENSE)
![Platform: Windows 10+](https://img.shields.io/badge/platform-Windows%2010%2B-8264b4)
![Stream Deck 6.5+](https://img.shields.io/badge/Stream%20Deck-6.5%2B-8264b4)
[![Built with Claude](https://img.shields.io/badge/built%20with-Claude-d97757?logo=claude&logoColor=white)](https://claude.com/claude-code)

A Stream Deck plugin for Windows that controls VoiceMeeter and shows its real state on the keys. It works with VoiceMeeter, Banana and Potato.

![Default icons of all actions](docs/keys.svg)

## Installation

1. Download `voicemeeter-deck.streamDeckPlugin` from the releases page, or build it yourself (see below), and double-click it.
2. In the Stream Deck app, drag an action from "VoiceMeeter Deck" onto a key and set it up.

Requirements: Windows 10, Stream Deck 6.5 and an installed VoiceMeeter. VoiceMeeter has to be running, for the MacroButton action its "MacroButtons" app as well.

## Actions

| Action | What it does | What the key shows |
|---|---|---|
| MacroButton | Triggers a MacroButton: toggle, or push (on while held) | On or off |
| Mute | Mutes a channel: toggle, push-to-talk, always mute or always unmute | Muted or audible |
| Volume | Makes a channel louder or quieter (step in dB, default 3) or sets a fixed value | Current value in dB |
| Restart Audio Engine | Restarts the audio engine, the audio drops out briefly. Triggers on a short press (default) or a long press (0.6 s) | Lights up for 1.5 s |

- Macros and channels are picked by name from a list. Macros can also be entered as a number (0 to 79).
- The channel list contains all inputs and outputs of the running VoiceMeeter edition, with the labels set in VoiceMeeter.
- Push-to-talk mutes the channel on release. Until the first press the channel stays as it is.
- The volume stays between -60 and 12 dB.

## Appearance

- Your own icon: select the state below the key preview, then change the image.
- MacroButton and Mute have a name per state. Volume shows its name above the value.
- A title typed into the title field of the app replaces the names and the live value.
- The settings are in English, or in German if the Stream Deck app is set to German.

## Behavior

- States are read every 200 ms, so changes made in VoiceMeeter show up on the keys too.
- The MacroButton action shows the state of the button, not the actual audio routing.
- There is no green check mark. The yellow warning triangle appears on errors, or if no macro or channel is selected.
- Multi actions have no holding: the restart triggers at once, push-to-talk switches to the selected state.
- The macro list comes from `Voicemeeter\MacroButtonConfig.xml` in the Documents folder. The file is only read. Its `index` starts at 1, the numbers in the plugin start at 0.

If something does not work, see `plugin.log` in the installed plugin folder below `%APPDATA%\Elgato\StreamDeck\Plugins\`.

## Building

Requirements: Go 1.26 or newer, Node.js and Bash.

```bash
go test ./...
bash build.sh
```

The result is `voicemeeter-deck.streamDeckPlugin`. For an update, raise `Version` in `manifest.json`. On GitHub, every push is built and tested, and a tag like `v1.5.0` creates a release with the package.

| File | Content |
|---|---|
| `main.go` | Connection to the Stream Deck, MacroButton action |
| `channel.go` | Mute and Volume actions |
| `restart.go` | Restart Audio Engine action |
| `macros.go` | Reads the MacroButtons configuration |
| `vm_windows.go` | Access to `VoicemeeterRemote64.dll` |
| `*_test.go` | Tests with a simulated Stream Deck and VoiceMeeter |
| `dev.kyobinoyo.flameaudio.sdPlugin/` | Manifest, translation (`de.json`), icons and settings pages (`ui/`) |

The internal ID `dev.kyobinoyo.flameaudio` has to stay the same, otherwise keys that are already set up lose their action.

## License

[MIT](LICENSE). The package also contains the licenses of the libraries it uses (`LICENSES.txt`).

This is an independent project. It is not affiliated with or endorsed by VB-Audio or Elgato. VoiceMeeter is a product of VB-Audio Software and is not included.
