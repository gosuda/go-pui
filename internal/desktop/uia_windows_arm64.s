#include "textflag.h"

// Go callbacks only get integer arguments. These functions move the floating
// point ones to integer registers and continue with the callback. The address
// is loaded in two steps, as one would change R27, which belongs to the caller.

// HRESULT ElementProviderFromPoint(this, double x, double y, out)
TEXT pointThunk<>(SB), NOSPLIT|NOFRAME, $0
	MOVD  R1, R3
	FMOVD F0, R1
	FMOVD F1, R2
	MOVD  $·pointCallback(SB), R10
	MOVD  (R10), R10
	JMP   (R10)

// HRESULT RangeFromPoint(this, struct { double x, y; }, out), which gets the
// struct in registers
TEXT textPointThunk<>(SB), NOSPLIT|NOFRAME, $0
	MOVD  R1, R3
	FMOVD F0, R1
	FMOVD F1, R2
	MOVD  $·textPointCallback(SB), R10
	MOVD  (R10), R10
	JMP   (R10)

// HRESULT SetValue(this, double value)
TEXT numberThunk<>(SB), NOSPLIT|NOFRAME, $0
	FMOVD F0, R1
	MOVD  $·numberCallback(SB), R10
	MOVD  (R10), R10
	JMP   (R10)

GLOBL ·pointThunk(SB), RODATA, $8
DATA ·pointThunk(SB)/8, $pointThunk<>(SB)

GLOBL ·numberThunk(SB), RODATA, $8
DATA ·numberThunk(SB)/8, $numberThunk<>(SB)

GLOBL ·textPointThunk(SB), RODATA, $8
DATA ·textPointThunk(SB)/8, $textPointThunk<>(SB)
