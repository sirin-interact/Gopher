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

		"sun/awt/windows/WToolkit.startToolkitThread(Ljava/lang/Runnable;Ljava/lang/ThreadGroup;)Z": value(0), // so the library starts one
		"sun/awt/windows/WToolkit.init()Z": value(1),
		"sun/awt/windows/WToolkit.eventLoop()V": func(t *vm.Thread, _ vm.Args) uint64 { // no window ever gets an event, and the thread is a daemon
			t.Block(func() { <-t.VM.Killing() })
			return 0
		},
		"sun/awt/windows/WToolkit.shutdown()V":                           value(0),
		"sun/awt/windows/WToolkit.setDynamicLayoutNative(Z)V":            value(0),
		"sun/awt/windows/WToolkit.isDynamicLayoutSupportedNative()Z":     value(0),
		"sun/awt/windows/WToolkit.setExtraMouseButtonsEnabledNative(Z)V": value(0),
		"sun/awt/windows/WToolkit.postDispose()V":                        value(0),
	} {
		m.Register(n, f)
	}
}
