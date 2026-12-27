#include "textflag.h"

#define EXPAND(rcon, off) \
	VAESKEYGENASSIST $rcon, X0, X1 \
	VPSHUFD $0xff, X1, X1          \
	VPSLLDQ $4, X0, X2             \
	VPXOR   X2, X0, X0             \
	VPSLLDQ $4, X2, X2             \
	VPXOR   X2, X0, X0             \
	VPSLLDQ $4, X2, X2             \
	VPXOR   X2, X0, X0             \
	VPXOR   X1, X0, X0             \
	VMOVDQU X0, off(BX)

// func expandKey(key *[16]byte, keys *[176]byte)
TEXT ·expandKey(SB), NOSPLIT, $0-16
	MOVQ    key+0(FP), AX
	MOVQ    keys+8(FP), BX
	VMOVDQU (AX), X0
	VMOVDQU X0, (BX)
	EXPAND(0x01, 16)
	EXPAND(0x02, 32)
	EXPAND(0x04, 48)
	EXPAND(0x08, 64)
	EXPAND(0x10, 80)
	EXPAND(0x20, 96)
	EXPAND(0x40, 112)
	EXPAND(0x80, 128)
	EXPAND(0x1b, 144)
	EXPAND(0x36, 160)
	RET

// func encrypt1(keys *[176]byte, reg *[16]byte, dst, src *byte, n int)
TEXT ·encrypt1(SB), NOSPLIT, $0-40
	MOVQ    keys+0(FP), AX
	MOVQ    reg+8(FP), BX
	MOVQ    dst+16(FP), DI
	MOVQ    src+24(FP), SI
	MOVQ    n+32(FP), CX
	VMOVDQU (BX), X0

next1:
	VPXOR       (AX), X0, X1
	VAESENC     16(AX), X1, X1
	VAESENC     32(AX), X1, X1
	VAESENC     48(AX), X1, X1
	VAESENC     64(AX), X1, X1
	VAESENC     80(AX), X1, X1
	VAESENC     96(AX), X1, X1
	VAESENC     112(AX), X1, X1
	VAESENC     128(AX), X1, X1
	VAESENC     144(AX), X1, X1
	VAESENCLAST 160(AX), X1, X1
	VMOVD       X1, R8
	XORB        (SI), R8
	MOVB        R8, (DI)
	VPSRLDQ     $1, X0, X0
	VPINSRB     $15, R8, X0, X0
	INCQ        SI
	INCQ        DI
	DECQ        CX
	JNZ         next1
	VMOVDQU     X0, (BX)
	RET

#define ROUND(op, off) \
	op (off+0)(AX), X8, X8     \
	op (off+16)(AX), X9, X9    \
	op (off+32)(AX), X10, X10  \
	op (off+48)(AX), X11, X11  \
	op (off+64)(AX), X12, X12  \
	op (off+80)(AX), X13, X13  \
	op (off+96)(AX), X14, X14  \
	op (off+112)(AX), X15, X15

#define FEEDBACK(state, reg, at) \
	VMOVD   state, R13          \
	XORB    (at)(CX*1), R13     \
	MOVB    R13, (at)(CX*1)     \
	VPSRLDQ $1, reg, reg        \
	VPINSRB $15, R13, reg, reg

// func encrypt8(keys *[1408]byte, regs *[128]byte, at *[8]*byte, n int)
TEXT ·encrypt8(SB), NOSPLIT, $0-32
	MOVQ    keys+0(FP), AX
	MOVQ    regs+8(FP), BX
	MOVQ    at+16(FP), CX
	MOVQ    0(CX), DI
	MOVQ    8(CX), SI
	MOVQ    16(CX), DX
	MOVQ    24(CX), R8
	MOVQ    32(CX), R9
	MOVQ    40(CX), R10
	MOVQ    48(CX), R11
	MOVQ    56(CX), R12
	MOVQ    n+24(FP), CX
	ADDQ    CX, DI
	ADDQ    CX, SI
	ADDQ    CX, DX
	ADDQ    CX, R8
	ADDQ    CX, R9
	ADDQ    CX, R10
	ADDQ    CX, R11
	ADDQ    CX, R12
	NEGQ    CX
	VMOVDQU 0(BX), X0
	VMOVDQU 16(BX), X1
	VMOVDQU 32(BX), X2
	VMOVDQU 48(BX), X3
	VMOVDQU 64(BX), X4
	VMOVDQU 80(BX), X5
	VMOVDQU 96(BX), X6
	VMOVDQU 112(BX), X7

next8:
	VPXOR 0(AX), X0, X8
	VPXOR 16(AX), X1, X9
	VPXOR 32(AX), X2, X10
	VPXOR 48(AX), X3, X11
	VPXOR 64(AX), X4, X12
	VPXOR 80(AX), X5, X13
	VPXOR 96(AX), X6, X14
	VPXOR 112(AX), X7, X15
	ROUND(VAESENC, 128)
	ROUND(VAESENC, 256)
	ROUND(VAESENC, 384)
	ROUND(VAESENC, 512)
	ROUND(VAESENC, 640)
	ROUND(VAESENC, 768)
	ROUND(VAESENC, 896)
	ROUND(VAESENC, 1024)
	ROUND(VAESENC, 1152)
	ROUND(VAESENCLAST, 1280)
	FEEDBACK(X8, X0, DI)
	FEEDBACK(X9, X1, SI)
	FEEDBACK(X10, X2, DX)
	FEEDBACK(X11, X3, R8)
	FEEDBACK(X12, X4, R9)
	FEEDBACK(X13, X5, R10)
	FEEDBACK(X14, X6, R11)
	FEEDBACK(X15, X7, R12)
	INCQ CX
	JNZ  next8

	VMOVDQU X0, 0(BX)
	VMOVDQU X1, 16(BX)
	VMOVDQU X2, 32(BX)
	VMOVDQU X3, 48(BX)
	VMOVDQU X4, 64(BX)
	VMOVDQU X5, 80(BX)
	VMOVDQU X6, 96(BX)
	VMOVDQU X7, 112(BX)
	RET
