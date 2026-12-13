package math

import (
	"math"
	"testing"
)

func TestMin(t *testing.T) {
	tests := []struct {
		i, j     int
		expected int
	}{
		{1, 2, 1},
		{2, 1, 1},
		{-1, 1, -1},
		{1, -1, -1},
		{-1, -2, -2},
		{0, 0, 0},
		{100, 50, 50},
		{-100, -50, -100},
		{math.MaxInt, math.MaxInt - 1, math.MaxInt - 1},
		{math.MinInt, math.MinInt + 1, math.MinInt},
	}

	for _, tt := range tests {
		result := Min(tt.i, tt.j)
		if result != tt.expected {
			t.Errorf("Min(%d, %d) = %d, want %d", tt.i, tt.j, result, tt.expected)
		}
	}
}

func TestMax(t *testing.T) {
	tests := []struct {
		i, j     int
		expected int
	}{
		{1, 2, 2},
		{2, 1, 2},
		{-1, 1, 1},
		{1, -1, 1},
		{-1, -2, -1},
		{0, 0, 0},
		{100, 50, 100},
		{-100, -50, -50},
		{math.MaxInt, math.MaxInt - 1, math.MaxInt},
		{math.MinInt, math.MinInt + 1, math.MinInt + 1},
	}

	for _, tt := range tests {
		result := Max(tt.i, tt.j)
		if result != tt.expected {
			t.Errorf("Max(%d, %d) = %d, want %d", tt.i, tt.j, result, tt.expected)
		}
	}
}

func TestPow(t *testing.T) {
	tests := []struct {
		i, j     int
		expected int
	}{
		{2, 0, 1},
		{2, 1, 2},
		{2, 2, 4},
		{2, 3, 8},
		{2, 10, 1024},
		{3, 3, 27},
		{5, 3, 125},
		{10, 2, 100},
		{10, 5, 100000},
		{1, 100, 1},
		{0, 5, 0},
		{-2, 3, -8},
		{-2, 4, 16},
	}

	for _, tt := range tests {
		result := Pow(tt.i, tt.j)
		if result != tt.expected {
			t.Errorf("Pow(%d, %d) = %d, want %d", tt.i, tt.j, result, tt.expected)
		}
	}
}

func TestPowNegativeExponent(t *testing.T) {
	tests := []struct {
		i, j     int
		expected int
	}{
		{2, -1, 1},
		{2, -2, 1},
		{10, -3, 1},
	}

	for _, tt := range tests {
		result := Pow(tt.i, tt.j)
		if result != tt.expected {
			t.Errorf("Pow(%d, %d) = %d, want %d", tt.i, tt.j, result, tt.expected)
		}
	}
}

func TestAbs(t *testing.T) {
	tests := []struct {
		input    int
		expected int
	}{
		{5, 5},
		{-5, 5},
		{0, 0},
		{100, 100},
		{-100, 100},
		{math.MaxInt, math.MaxInt},
	}

	for _, tt := range tests {
		result := Abs(tt.input)
		if result != tt.expected {
			t.Errorf("Abs(%d) = %d, want %d", tt.input, result, tt.expected)
		}
	}

	t.Run("MinIntOverflow", func(t *testing.T) {
		result := Abs(math.MinInt)
		if result != math.MaxInt {
			t.Errorf("Abs(math.MinInt) = %d, want %d", result, math.MaxInt)
		}
	})
}

func BenchmarkMin(b *testing.B) {
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Min(i, i+1)
	}
}

func BenchmarkMax(b *testing.B) {
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Max(i, i+1)
	}
}

func BenchmarkPow(b *testing.B) {
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Pow(2, 10)
	}
}

func BenchmarkAbs(b *testing.B) {
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Abs(i)
	}
}
