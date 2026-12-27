#include "textflag.h"

// func Pause(n uint32)
TEXT ·Pause(SB), NOSPLIT, $0-4
	MOVL  n+0(FP), AX
	TESTL AX, AX
	JZ    done
loop:
	PAUSE
	DECL  AX
	JNZ   loop
done:
	RET
