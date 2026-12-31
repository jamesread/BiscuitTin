package app

import (
	"regexp"

	rl "github.com/gen2brain/raylib-go/raylib"
	"go.uber.org/zap"
)

// steamVirtualPad matches the names of the virtual pads Steam Input creates
// through uinput ("Microsoft X-Box 360 pad 0") for a controller it manages.
// The kernel's xpad driver names a real Xbox 360 pad without the number.
var steamVirtualPad = regexp.MustCompile(`^Microsoft X-Box 360 pad \d+$`)

// usablePads is which gamepad slots the launcher reads, refreshed once a
// frame by refreshPads.
var usablePads struct {
	names  [maxGamepads]string
	usable [maxGamepads]bool
}

// refreshPads rereads the connected gamepads. Steam's virtual pads mirror a
// physical controller that is also connected, which would show it twice, so
// they are left out while a physical pad is connected. A controller that is
// only visible through Steam (one Steam reads directly) still works.
func refreshPads() {
	names := connectedPads()
	if names == usablePads.names {
		return
	}
	usablePads.names = names
	usablePads.usable = choosePads(names)
	logIgnoredPads(names, usablePads.usable)
}

// connectedPads is each slot's gamepad name, or "" for an empty slot.
func connectedPads() [maxGamepads]string {
	var names [maxGamepads]string
	for g := range int32(maxGamepads) {
		if rl.IsGamepadAvailable(g) {
			names[g] = rl.GetGamepadName(g)
		}
	}
	return names
}

func logIgnoredPads(names [maxGamepads]string, usable [maxGamepads]bool) {
	for g, name := range names {
		if name != "" && !usable[g] {
			lg().Info("ignoring Steam virtual gamepad", zap.Int("slot", g), zap.String("name", name))
		}
	}
}

// choosePads marks the slots to read: every connected pad, except Steam
// virtual pads when a physical pad is also connected. An empty name is an
// empty slot.
func choosePads(names [maxGamepads]string) [maxGamepads]bool {
	skipVirtual := hasPhysicalPad(names)
	var usable [maxGamepads]bool
	for g, name := range names {
		usable[g] = name != "" && (!skipVirtual || !steamVirtualPad.MatchString(name))
	}
	return usable
}

func hasPhysicalPad(names [maxGamepads]string) bool {
	for _, name := range names {
		if name != "" && !steamVirtualPad.MatchString(name) {
			return true
		}
	}
	return false
}

// padAvailable is rl.IsGamepadAvailable for the pads the launcher reads.
func padAvailable(g int32) bool {
	if g < 0 || g >= maxGamepads {
		return false
	}
	return usablePads.usable[g] && rl.IsGamepadAvailable(g)
}
