package crypt

// onEachPath runs f with every way to encrypt that this CPU has.
func onEachPath(f func(name string)) {
	defer func(a, v bool) { accelerated, vaes = a, v }(accelerated, vaes)
	if vaes {
		f("vaes")
	}
	vaes = false
	if accelerated {
		f("aesni")
	}
	accelerated = false
	f("generic")
}
