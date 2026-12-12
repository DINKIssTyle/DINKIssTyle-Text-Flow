package phonon

import "golang.org/x/sys/cpu"

func cpuid(eax, ecx uint32) (a, b, c, d uint32)

func supportsX86V3() bool {
	_, _, c, _ := cpuid(1, 0)
	_, _, ext, _ := cpuid(0x80000001, 0)
	return cpu.X86.HasAVX2 && cpu.X86.HasFMA && cpu.X86.HasBMI1 && cpu.X86.HasBMI2 &&
		cpu.X86.HasSSE3 && cpu.X86.HasSSSE3 && cpu.X86.HasSSE41 && cpu.X86.HasSSE42 && cpu.X86.HasPOPCNT &&
		c&(1<<29) != 0 && c&(1<<22) != 0 && c&(1<<13) != 0 && ext&(1<<5) != 0
}
