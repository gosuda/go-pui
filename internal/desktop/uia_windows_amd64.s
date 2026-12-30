#include "textflag.h"

// Go callbacks only get integer arguments. These functions move the floating
// point ones to integer registers and continue with the callback.

// HRESULT ElementProviderFromPoint(this, double x, double y, out)
TEXT pointThunk<>(SB), NOSPLIT|NOFRAME, $0
	MOVQ X1, DX
	MOVQ X2, R8
	MOVQ ·pointCallback(SB), AX
	JMP  AX

// HRESULT SetValue(this, double value)
TEXT numberThunk<>(SB), NOSPLIT|NOFRAME, $0
	MOVQ X1, DX
	MOVQ ·numberCallback(SB), AX
	JMP  AX

GLOBL ·pointThunk(SB), RODATA, $8
DATA ·pointThunk(SB)/8, $pointThunk<>(SB)

GLOBL ·numberThunk(SB), RODATA, $8
DATA ·numberThunk(SB)/8, $numberThunk<>(SB)
