#include "textflag.h"

// func guard() *uintptr
TEXT ·guard(SB), NOSPLIT, $0-8
	MOVQ TLS, CX
	MOVQ 0(CX)(TLS*1), AX
	ADDQ $16, AX // g.stackguard0, as in roma/wazero
	MOVQ AX, ret+0(FP)
	RET
