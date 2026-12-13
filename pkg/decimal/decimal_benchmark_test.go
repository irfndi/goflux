package decimal

import "testing"

var decimalSink Decimal

func BenchmarkDecimalAdd(b *testing.B) {
	a := NewFromString("123.456789")
	c := NewFromString("78.901234")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		decimalSink = a.Add(c)
	}
}

func BenchmarkDecimalAddMulDiv(b *testing.B) {
	a := NewFromString("123.456789")
	c := NewFromString("78.901234")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		decimalSink = decimalSink.Add(a).Mul(c).Div(a)
	}
}

func BenchmarkDecimalNewFromString(b *testing.B) {
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		decimalSink = NewFromString("123.456789")
	}
}

func BenchmarkDecimalNewFromStringHighPrecision(b *testing.B) {
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		decimalSink = NewFromString("123456789.123456789012345678")
	}
}

func BenchmarkDecimalCmp(b *testing.B) {
	a := NewFromString("123.456789")
	c := NewFromString("78.901234")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if a.GT(c) {
			decimalSink = a
		}
	}
}
