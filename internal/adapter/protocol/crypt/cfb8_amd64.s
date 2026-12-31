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

// func cpuid7() (ebx, ecx uint32)
TEXT ·cpuid7(SB), NOSPLIT, $0-8
	MOVL $7, AX
	XORL CX, CX
	CPUID
	MOVL BX, ebx+0(FP)
	MOVL CX, ecx+4(FP)
	RET

#define ALL8(op) \
	op X8, X0, X0 \
	op X8, X1, X1 \
	op X8, X2, X2 \
	op X8, X3, X3 \
	op X8, X4, X4 \
	op X8, X5, X5 \
	op X8, X6, X6 \
	op X8, X7, X7

#define ALL16(op) \
	op Y8, Y0, Y0 \
	op Y8, Y1, Y1 \
	op Y8, Y2, Y2 \
	op Y8, Y3, Y3 \
	op Y8, Y4, Y4 \
	op Y8, Y5, Y5 \
	op Y8, Y6, Y6 \
	op Y8, Y7, Y7

// func decryptNI(keys *[176]byte, win, dst, src *byte, n int)
TEXT ·decryptNI(SB), NOSPLIT, $0-40
	MOVQ keys+0(FP), AX
	MOVQ win+8(FP), BX
	MOVQ dst+16(FP), DI
	MOVQ src+24(FP), SI
	MOVQ n+32(FP), CX

back8:
	SUBQ    $8, CX
	VMOVDQU (AX), X8
	VPXOR   0(BX)(CX*1), X8, X0
	VPXOR   1(BX)(CX*1), X8, X1
	VPXOR   2(BX)(CX*1), X8, X2
	VPXOR   3(BX)(CX*1), X8, X3
	VPXOR   4(BX)(CX*1), X8, X4
	VPXOR   5(BX)(CX*1), X8, X5
	VPXOR   6(BX)(CX*1), X8, X6
	VPXOR   7(BX)(CX*1), X8, X7
	VMOVDQU 16(AX), X8
	ALL8(VAESENC)
	VMOVDQU 32(AX), X8
	ALL8(VAESENC)
	VMOVDQU 48(AX), X8
	ALL8(VAESENC)
	VMOVDQU 64(AX), X8
	ALL8(VAESENC)
	VMOVDQU 80(AX), X8
	ALL8(VAESENC)
	VMOVDQU 96(AX), X8
	ALL8(VAESENC)
	VMOVDQU 112(AX), X8
	ALL8(VAESENC)
	VMOVDQU 128(AX), X8
	ALL8(VAESENC)
	VMOVDQU 144(AX), X8
	ALL8(VAESENC)
	VMOVDQU 160(AX), X8
	ALL8(VAESENCLAST)

	// the first byte of each state, in order
	VPUNPCKLBW X1, X0, X0
	VPUNPCKLBW X3, X2, X2
	VPUNPCKLBW X5, X4, X4
	VPUNPCKLBW X7, X6, X6
	VPUNPCKLWD X2, X0, X0
	VPUNPCKLWD X6, X4, X4
	VPUNPCKLDQ X4, X0, X0
	VMOVQ      X0, R8
	XORQ       (SI)(CX*1), R8
	MOVQ       R8, (DI)(CX*1)
	TESTQ      CX, CX
	JNZ        back8
	RET

#define WINDOWS(k, lo, hi) \
	VMOVDQU     (k)(BX)(CX*1), lo          \
	VINSERTI128 $1, (k+8)(BX)(CX*1), hi, hi \
	VPXOR       Y8, hi, hi

// func decryptVAES(keys *[176]byte, win, dst, src *byte, n int)
TEXT ·decryptVAES(SB), NOSPLIT, $0-40
	MOVQ keys+0(FP), AX
	MOVQ win+8(FP), BX
	MOVQ dst+16(FP), DI
	MOVQ src+24(FP), SI
	MOVQ n+32(FP), CX

back16:
	SUBQ           $16, CX
	VBROADCASTI128 (AX), Y8
	WINDOWS(0, X0, Y0)
	WINDOWS(1, X1, Y1)
	WINDOWS(2, X2, Y2)
	WINDOWS(3, X3, Y3)
	WINDOWS(4, X4, Y4)
	WINDOWS(5, X5, Y5)
	WINDOWS(6, X6, Y6)
	WINDOWS(7, X7, Y7)
	VBROADCASTI128 16(AX), Y8
	ALL16(VAESENC)
	VBROADCASTI128 32(AX), Y8
	ALL16(VAESENC)
	VBROADCASTI128 48(AX), Y8
	ALL16(VAESENC)
	VBROADCASTI128 64(AX), Y8
	ALL16(VAESENC)
	VBROADCASTI128 80(AX), Y8
	ALL16(VAESENC)
	VBROADCASTI128 96(AX), Y8
	ALL16(VAESENC)
	VBROADCASTI128 112(AX), Y8
	ALL16(VAESENC)
	VBROADCASTI128 128(AX), Y8
	ALL16(VAESENC)
	VBROADCASTI128 144(AX), Y8
	ALL16(VAESENC)
	VBROADCASTI128 160(AX), Y8
	ALL16(VAESENCLAST)

	// the first byte of each state: those of the low halves, then those of the high halves
	VPUNPCKLBW Y1, Y0, Y0
	VPUNPCKLBW Y3, Y2, Y2
	VPUNPCKLBW Y5, Y4, Y4
	VPUNPCKLBW Y7, Y6, Y6
	VPUNPCKLWD Y2, Y0, Y0
	VPUNPCKLWD Y6, Y4, Y4
	VPUNPCKLDQ Y4, Y0, Y0
	VPERMQ     $0x08, Y0, Y0
	VPXOR      (SI)(CX*1), X0, X0
	VMOVDQU    X0, (DI)(CX*1)
	TESTQ      CX, CX
	JNZ        back16
	VZEROUPPER
	RET

// One register holds two lanes. Their plain text lies in stage: sixteen zeros, a block of the low lane, one of the high
// lane, and so on. A register does not keep the last sixteen bytes of cipher text but those of the key stream. What it
// lacks is the plain text at the same place, and one load from stage has that for both lanes. Where there is no key
// stream yet, the load brings bytes of the block before instead, which ENTER takes out once for each block. So no byte
// leaves a register for memory and comes back, as it does in encrypt8.
#define STRIDE 1040

#define STAGE(k) \
	MOVQ        (16*k)(R8), R10                 \
	VMOVDQU     (R10)(CX*1), X8                 \
	MOVQ        (16*k+8)(R8), R10               \
	VINSERTI128 $1, (R10)(CX*1), Y8, Y8         \
	VMOVDQU     Y8, (STRIDE*k+16)(SI)(CX*2)

#define ENTER(k, reg) \
	VPXOR (STRIDE*k)(SI), reg, reg

#define LEAVE(k, lo, hi) \
	VPXOR        (STRIDE*k+16)(SI), hi, hi \
	MOVQ         (16*k)(R9), R10           \
	VMOVDQU      lo, (R10)(DI*1)           \
	MOVQ         (16*k+8)(R9), R10         \
	VEXTRACTI128 $1, hi, (R10)(DI*1)

#define LOW_WINDOWS \
	VPXOR (STRIDE*0)(SI)(CX*1), Y0, Y8  \
	VPXOR (STRIDE*1)(SI)(CX*1), Y1, Y9  \
	VPXOR (STRIDE*2)(SI)(CX*1), Y2, Y10 \
	VPXOR (STRIDE*3)(SI)(CX*1), Y3, Y11

#define HIGH_WINDOWS \
	VPXOR (STRIDE*4)(SI)(CX*1), Y4, Y12 \
	VPXOR (STRIDE*5)(SI)(CX*1), Y5, Y13 \
	VPXOR (STRIDE*6)(SI)(CX*1), Y6, Y14 \
	VPXOR (STRIDE*7)(SI)(CX*1), Y7, Y15

#define LOW_ROUND(op, off) \
	op (off+0)(AX), Y8, Y8    \
	op (off+32)(AX), Y9, Y9   \
	op (off+64)(AX), Y10, Y10 \
	op (off+96)(AX), Y11, Y11

#define HIGH_ROUND(op, off) \
	op (off+128)(AX), Y12, Y12 \
	op (off+160)(AX), Y13, Y13 \
	op (off+192)(AX), Y14, Y14 \
	op (off+224)(AX), Y15, Y15

#define LOW_SHIFT \
	VPALIGNR $1, Y0, Y8, Y0  \
	VPALIGNR $1, Y1, Y9, Y1  \
	VPALIGNR $1, Y2, Y10, Y2 \
	VPALIGNR $1, Y3, Y11, Y3

#define HIGH_SHIFT \
	VPALIGNR $1, Y4, Y12, Y4 \
	VPALIGNR $1, Y5, Y13, Y5 \
	VPALIGNR $1, Y6, Y14, Y6 \
	VPALIGNR $1, Y7, Y15, Y7

// func encryptVAES8(keys *[2816]byte, regs *[256]byte, stage *[8320]byte, from, to *[16]*byte, blocks int)
TEXT ·encryptVAES8(SB), NOSPLIT, $0-48
	MOVQ keys+0(FP), AX
	MOVQ regs+8(FP), BX
	MOVQ stage+16(FP), SI
	MOVQ from+24(FP), R8
	MOVQ to+32(FP), R9
	MOVQ blocks+40(FP), DX
	MOVQ DX, R12
	SHLQ $4, R12
	XORQ CX, CX

stage8:
	STAGE(0)
	STAGE(1)
	STAGE(2)
	STAGE(3)
	ADDQ $16, CX
	CMPQ CX, R12
	JNE  stage8

	VMOVDQU 0(BX), Y0
	VMOVDQU 32(BX), Y1
	VMOVDQU 64(BX), Y2
	VMOVDQU 96(BX), Y3
	XORQ    DI, DI

block8:
	ENTER(0, Y0)
	ENTER(1, Y1)
	ENTER(2, Y2)
	ENTER(3, Y3)
	XORQ CX, CX

step8:
	LOW_WINDOWS
	LOW_ROUND(VPXOR, 0)
	LOW_ROUND(VAESENC, 256)
	LOW_ROUND(VAESENC, 512)
	LOW_ROUND(VAESENC, 768)
	LOW_ROUND(VAESENC, 1024)
	LOW_ROUND(VAESENC, 1280)
	LOW_ROUND(VAESENC, 1536)
	LOW_ROUND(VAESENC, 1792)
	LOW_ROUND(VAESENC, 2048)
	LOW_ROUND(VAESENC, 2304)
	LOW_ROUND(VAESENCLAST, 2560)
	LOW_SHIFT
	INCQ CX
	CMPQ CX, $16
	JNE  step8

	LEAVE(0, X0, Y0)
	LEAVE(1, X1, Y1)
	LEAVE(2, X2, Y2)
	LEAVE(3, X3, Y3)
	ADDQ $16, DI
	ADDQ $32, SI
	DECQ DX
	JNZ  block8

	VMOVDQU Y0, 0(BX)
	VMOVDQU Y1, 32(BX)
	VMOVDQU Y2, 64(BX)
	VMOVDQU Y3, 96(BX)
	VZEROUPPER
	RET

// func encryptVAES16(keys *[2816]byte, regs *[256]byte, stage *[8320]byte, from, to *[16]*byte, blocks int)
TEXT ·encryptVAES16(SB), NOSPLIT, $0-48
	MOVQ keys+0(FP), AX
	MOVQ regs+8(FP), BX
	MOVQ stage+16(FP), SI
	MOVQ from+24(FP), R8
	MOVQ to+32(FP), R9
	MOVQ blocks+40(FP), DX
	MOVQ DX, R12
	SHLQ $4, R12
	XORQ CX, CX

stage16:
	STAGE(0)
	STAGE(1)
	STAGE(2)
	STAGE(3)
	STAGE(4)
	STAGE(5)
	STAGE(6)
	STAGE(7)
	ADDQ $16, CX
	CMPQ CX, R12
	JNE  stage16

	VMOVDQU 0(BX), Y0
	VMOVDQU 32(BX), Y1
	VMOVDQU 64(BX), Y2
	VMOVDQU 96(BX), Y3
	VMOVDQU 128(BX), Y4
	VMOVDQU 160(BX), Y5
	VMOVDQU 192(BX), Y6
	VMOVDQU 224(BX), Y7
	XORQ    DI, DI

block16:
	ENTER(0, Y0)
	ENTER(1, Y1)
	ENTER(2, Y2)
	ENTER(3, Y3)
	ENTER(4, Y4)
	ENTER(5, Y5)
	ENTER(6, Y6)
	ENTER(7, Y7)
	XORQ CX, CX

step16:
	LOW_WINDOWS
	HIGH_WINDOWS
	LOW_ROUND(VPXOR, 0)
	HIGH_ROUND(VPXOR, 0)
	LOW_ROUND(VAESENC, 256)
	HIGH_ROUND(VAESENC, 256)
	LOW_ROUND(VAESENC, 512)
	HIGH_ROUND(VAESENC, 512)
	LOW_ROUND(VAESENC, 768)
	HIGH_ROUND(VAESENC, 768)
	LOW_ROUND(VAESENC, 1024)
	HIGH_ROUND(VAESENC, 1024)
	LOW_ROUND(VAESENC, 1280)
	HIGH_ROUND(VAESENC, 1280)
	LOW_ROUND(VAESENC, 1536)
	HIGH_ROUND(VAESENC, 1536)
	LOW_ROUND(VAESENC, 1792)
	HIGH_ROUND(VAESENC, 1792)
	LOW_ROUND(VAESENC, 2048)
	HIGH_ROUND(VAESENC, 2048)
	LOW_ROUND(VAESENC, 2304)
	HIGH_ROUND(VAESENC, 2304)
	LOW_ROUND(VAESENCLAST, 2560)
	HIGH_ROUND(VAESENCLAST, 2560)
	LOW_SHIFT
	HIGH_SHIFT
	INCQ CX
	CMPQ CX, $16
	JNE  step16

	LEAVE(0, X0, Y0)
	LEAVE(1, X1, Y1)
	LEAVE(2, X2, Y2)
	LEAVE(3, X3, Y3)
	LEAVE(4, X4, Y4)
	LEAVE(5, X5, Y5)
	LEAVE(6, X6, Y6)
	LEAVE(7, X7, Y7)
	ADDQ $16, DI
	ADDQ $32, SI
	DECQ DX
	JNZ  block16

	VMOVDQU Y0, 0(BX)
	VMOVDQU Y1, 32(BX)
	VMOVDQU Y2, 64(BX)
	VMOVDQU Y3, 96(BX)
	VMOVDQU Y4, 128(BX)
	VMOVDQU Y5, 160(BX)
	VMOVDQU Y6, 192(BX)
	VMOVDQU Y7, 224(BX)
	VZEROUPPER
	RET
