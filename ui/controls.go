package ui

import (
	"encoding/json"
	"fmt"

	"github.com/fogleman/nes/nes"
	"github.com/go-gl/glfw/v3.3/glfw"
)

// Actions a player can bind keys to: the controller's buttons plus turbo
// versions of A and B.
const (
	actionUp = iota
	actionDown
	actionLeft
	actionRight
	actionA
	actionB
	actionTurboA
	actionTurboB
	actionSelect
	actionStart
	numActions
)

var actionNames = [numActions]string{
	"Up", "Down", "Left", "Right", "A", "B", "Turbo A", "Turbo B", "Select", "Start",
}

// actionKeys are the JSON names of the actions in settings.json.
var actionKeys = [numActions]string{
	"up", "down", "left", "right", "a", "b", "turbo_a", "turbo_b", "select", "start",
}

// KeyBindings maps each action to a key (glfw.KeyUnknown: none).
type KeyBindings [numActions]glfw.Key

// defaultKeys: player 1 keeps the original keys; player 2 gets the I/J/K/L
// block with G/H as B/A.
var defaultKeys = [2]KeyBindings{
	{glfw.KeyUp, glfw.KeyDown, glfw.KeyLeft, glfw.KeyRight,
		glfw.KeyZ, glfw.KeyX, glfw.KeyA, glfw.KeyS, glfw.KeyRightShift, glfw.KeyEnter},
	{glfw.KeyI, glfw.KeyK, glfw.KeyJ, glfw.KeyL,
		glfw.KeyH, glfw.KeyG, glfw.KeyU, glfw.KeyY, glfw.KeyO, glfw.KeyP},
}

// reservedKey reports whether a key has a fixed use in the game view
// (menu, save slots, screenshot, reset, recording) and cannot be bound.
func reservedKey(key glfw.Key) bool {
	switch key {
	case glfw.KeyEscape, glfw.KeySpace, glfw.KeyR, glfw.KeyTab:
		return true
	}
	return key >= glfw.Key0 && key <= glfw.Key9
}

var specialKeyNames = map[glfw.Key]string{
	glfw.KeyUp: "Up", glfw.KeyDown: "Down", glfw.KeyLeft: "Left", glfw.KeyRight: "Right",
	glfw.KeyEnter: "Enter", glfw.KeyKPEnter: "KP Enter", glfw.KeyBackspace: "Backspace",
	glfw.KeyLeftShift: "L Shift", glfw.KeyRightShift: "R Shift",
	glfw.KeyLeftControl: "L Ctrl", glfw.KeyRightControl: "R Ctrl",
	glfw.KeyLeftAlt: "L Alt", glfw.KeyRightAlt: "R Alt",
	glfw.KeyLeftSuper: "L Cmd", glfw.KeyRightSuper: "R Cmd",
	glfw.KeyInsert: "Insert", glfw.KeyDelete: "Delete", glfw.KeyHome: "Home", glfw.KeyEnd: "End",
	glfw.KeyPageUp: "Page Up", glfw.KeyPageDown: "Page Down", glfw.KeyCapsLock: "Caps Lock",
	glfw.KeyApostrophe: "'", glfw.KeyComma: ",", glfw.KeyMinus: "-", glfw.KeyPeriod: ".",
	glfw.KeySlash: "/", glfw.KeySemicolon: ";", glfw.KeyEqual: "=", glfw.KeyLeftBracket: "[",
	glfw.KeyBackslash: "\\", glfw.KeyRightBracket: "]", glfw.KeyGraveAccent: "`",
}

// keyName is a short label for a key, in characters the menu font has.
func keyName(key glfw.Key) string {
	switch {
	case key == glfw.KeyUnknown:
		return "-"
	case key >= glfw.KeyA && key <= glfw.KeyZ:
		return string(rune('A' + key - glfw.KeyA))
	case key >= glfw.Key0 && key <= glfw.Key9:
		return string(rune('0' + key - glfw.Key0))
	case key >= glfw.KeyF1 && key <= glfw.KeyF25:
		return fmt.Sprintf("F%d", key-glfw.KeyF1+1)
	case key >= glfw.KeyKP0 && key <= glfw.KeyKP9:
		return fmt.Sprintf("KP %d", key-glfw.KeyKP0)
	}
	if name, ok := specialKeyNames[key]; ok {
		return name
	}
	return fmt.Sprintf("Key %d", key)
}

// readKeys returns the buttons a player holds on the keyboard. turbo is
// whether the turbo buttons are pressed in this frame.
func readKeys(window *glfw.Window, keys *KeyBindings, turbo bool) [8]bool {
	down := func(action int) bool {
		key := keys[action]
		return key != glfw.KeyUnknown && window.GetKey(key) == glfw.Press
	}
	var result [8]bool
	result[nes.ButtonA] = down(actionA) || turbo && down(actionTurboA)
	result[nes.ButtonB] = down(actionB) || turbo && down(actionTurboB)
	result[nes.ButtonSelect] = down(actionSelect)
	result[nes.ButtonStart] = down(actionStart)
	result[nes.ButtonUp] = down(actionUp)
	result[nes.ButtonDown] = down(actionDown)
	result[nes.ButtonLeft] = down(actionLeft)
	result[nes.ButtonRight] = down(actionRight)
	return result
}

// gamepads returns the first two connected joysticks, for players 1 and
// 2; missing ones are -1.
func gamepads() [2]glfw.Joystick {
	pads := [2]glfw.Joystick{-1, -1}
	n := 0
	for joy := glfw.Joystick1; joy <= glfw.JoystickLast && n < 2; joy++ {
		if joy.Present() {
			pads[n] = joy
			n++
		}
	}
	return pads
}

// readJoystick returns the buttons held on a joystick. Controllers GLFW
// knows (most Xbox, PlayStation, Switch and 8BitDo pads) use the standard
// gamepad layout: the bottom face button is B and the right one A, like a
// NES pad, with the left and top ones as turbo B and turbo A, Back/Select
// and Start, and the d-pad or left stick. Others fall back to raw button
// numbers.
func readJoystick(joy glfw.Joystick, turbo bool) [8]bool {
	var result [8]bool
	if joy < 0 || !joy.Present() {
		return result
	}
	if joy.IsGamepad() {
		if s := joy.GetGamepadState(); s != nil {
			pressed := func(b glfw.GamepadButton) bool { return s.Buttons[b] == glfw.Press }
			x, y := s.Axes[glfw.AxisLeftX], s.Axes[glfw.AxisLeftY]
			result[nes.ButtonA] = pressed(glfw.ButtonB) || turbo && pressed(glfw.ButtonY)
			result[nes.ButtonB] = pressed(glfw.ButtonA) || turbo && pressed(glfw.ButtonX)
			result[nes.ButtonSelect] = pressed(glfw.ButtonBack)
			result[nes.ButtonStart] = pressed(glfw.ButtonStart)
			result[nes.ButtonUp] = pressed(glfw.ButtonDpadUp) || y < -0.5
			result[nes.ButtonDown] = pressed(glfw.ButtonDpadDown) || y > 0.5
			result[nes.ButtonLeft] = pressed(glfw.ButtonDpadLeft) || x < -0.5
			result[nes.ButtonRight] = pressed(glfw.ButtonDpadRight) || x > 0.5
			return result
		}
	}
	axes := joy.GetAxes()
	buttons := joy.GetButtons()
	if len(buttons) < 8 || len(axes) < 2 {
		return result
	}
	result[nes.ButtonA] = buttons[0] == 1 || (turbo && buttons[2] == 1)
	result[nes.ButtonB] = buttons[1] == 1 || (turbo && buttons[3] == 1)
	result[nes.ButtonSelect] = buttons[6] == 1
	result[nes.ButtonStart] = buttons[7] == 1
	result[nes.ButtonUp] = axes[1] < -0.5
	result[nes.ButtonDown] = axes[1] > 0.5
	result[nes.ButtonLeft] = axes[0] < -0.5
	result[nes.ButtonRight] = axes[0] > 0.5
	return result
}

// joystickReset reports whether both shoulder buttons are held, which
// opens and closes the system menu from a controller.
func joystickReset(joy glfw.Joystick) bool {
	if joy < 0 || !joy.Present() {
		return false
	}
	if joy.IsGamepad() {
		if s := joy.GetGamepadState(); s != nil {
			return s.Buttons[glfw.ButtonLeftBumper] == glfw.Press &&
				s.Buttons[glfw.ButtonRightBumper] == glfw.Press
		}
	}
	buttons := joy.GetButtons()
	return len(buttons) >= 6 && buttons[4] == 1 && buttons[5] == 1
}

// playerButtons returns the buttons player (0 or 1) holds, on the keyboard
// and on that player's gamepad.
func playerButtons(window *glfw.Window, s *Settings, player int, turbo bool) [8]bool {
	return combineButtons(readKeys(window, &s.Keys[player], turbo),
		readJoystick(gamepads()[player], turbo))
}

// MarshalJSON writes the bindings as {"up": key, ...}, with GLFW key codes
// (-1 for none).
func (k KeyBindings) MarshalJSON() ([]byte, error) {
	m := make(map[string]int, numActions)
	for i, key := range k {
		m[actionKeys[i]] = int(key)
	}
	return json.Marshal(m)
}

// UnmarshalJSON reads bindings written by MarshalJSON; actions it does not
// name keep their current keys.
func (k *KeyBindings) UnmarshalJSON(data []byte) error {
	var m map[string]int
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	for i, name := range actionKeys {
		if key, ok := m[name]; ok && key >= int(glfw.KeyUnknown) && key <= int(glfw.KeyLast) {
			k[i] = glfw.Key(key)
		}
	}
	return nil
}

// bind assigns key to a player's action. A key belongs to one action only:
// if another action (of either player) has it, that action takes over the
// key this one had, so the two swap.
func (s *Settings) bind(player, action int, key glfw.Key) {
	old := s.Keys[player][action]
	for p := range s.Keys {
		for a, k := range s.Keys[p] {
			if k == key && key != glfw.KeyUnknown && (p != player || a != action) {
				s.Keys[p][a] = old
			}
		}
	}
	s.Keys[player][action] = key
}
