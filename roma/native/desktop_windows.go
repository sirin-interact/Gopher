package native

import "github.com/sirin-interact/gopher/roma/vm"

// registerScreens is for the classes that the library has for the screens of Windows. Programs are headless here, but drawing into images
// asks for them as well.
func registerScreens(m *vm.VM) {
	value := func(v int32) vm.Native { return func(*vm.Thread, vm.Args) uint64 { return vm.Int(v) } }
	for n, f := range map[string]vm.Native{
		"sun/awt/PlatformGraphicsInfo.hasDisplays0()Z":         value(0),
		"sun/java2d/windows/WindowsFlags.initNativeFlags()Z":   value(0),
		"sun/awt/Win32GraphicsEnvironment.initDisplay()V":      value(0),
		"sun/awt/Win32GraphicsEnvironment.getNumScreens()I":    value(0),
		"sun/awt/Win32GraphicsEnvironment.getDefaultScreen()I": value(0),
		"sun/awt/Win32GraphicsEnvironment.getXResolution()I":   value(96),
		"sun/awt/Win32GraphicsEnvironment.getYResolution()I":   value(96),
		"sun/awt/Win32GraphicsEnvironment.isVistaOS()Z":        value(1),
	} {
		m.Register(n, f)
	}
}
