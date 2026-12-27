#include "textflag.h"

// ISB, because YIELD does nothing on most cores.
// func Pause(n uint32)
TEXT ·Pause(SB), NOSPLIT, $0-4
	MOVWU n+0(FP), R0
	CBZ   R0, done
loop:
	ISB   $15
	SUB   $1, R0
	CBNZ  R0, loop
done:
	RET
