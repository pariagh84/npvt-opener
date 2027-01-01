//go:build !windows

package ui

// roomFor is only needed on Windows; the other systems fit the window themselves.
func roomFor(height float32) float32 { return height }
