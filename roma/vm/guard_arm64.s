#include "textflag.h"

// func guard() *uintptr
TEXT ·guard(SB), NOSPLIT, $0-8
	ADD $16, g, R0 // g.stackguard0, as in roma/wazero
	MOVD R0, ret+0(FP)
	RET
