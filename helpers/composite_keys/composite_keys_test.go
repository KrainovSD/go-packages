package compositekeys

import (
	"testing"
)

func TestCompositeKeys(t *testing.T) {
	var first8 = uint8(0xFF)
	var first16, second16 = uint16(0xFFFF), uint16(0xABCD)
	var first32, second32 = uint32(0xFFFFFFFF), uint32(0xABCDEF01)
	if p1, p2 := ParseKey8_16(Key8_16(first8, second16)); p1 != first8 || p2 != second16 {
		t.Errorf("8_16: expected (%d, %d), got (%d, %d)", first8, second16, p1, p2)
	}
	if p1, p2 := ParseKey8_32(Key8_32(first8, second32)); p1 != first8 || p2 != second32 {
		t.Errorf("8_32: expected (%d, %d), got (%d, %d)", first8, second32, p1, p2)
	}
	if p1, p2 := ParseKey16_16(Key16_16(first16, second16)); p1 != first16 || p2 != second16 {
		t.Errorf("16_16: expected (%d, %d), got (%d, %d)", first16, second16, p1, p2)
	}
	if p1, p2 := ParseKey16_32(Key16_32(first16, second32)); p1 != first16 || p2 != second32 {
		t.Errorf("16_32: expected (%d, %d), got (%d, %d)", first16, second32, p1, p2)
	}
	if p1, p2 := ParseKey32_32(Key32_32(first32, second32)); p1 != first32 || p2 != second32 {
		t.Errorf("32_32: expected (%d, %d), got (%d, %d)", first32, second32, p1, p2)
	}
	if p1, p2, p3 := ParseKey32_16_16(Key32_16_16(first32, second16, second16)); p1 != first32 || p2 != second16 || p3 != second16 {
		t.Errorf("32_16_16: expected (%d, %d, %d), got (%d, %d, %d)", first32, second16, second16, p1, p2, p3)
	}
	if p1, p2, p3 := ParseKey16_16_32(Key16_16_32(first16, second16, second32)); p1 != first16 || p2 != second16 || p3 != second32 {
		t.Errorf("16_16_32: expected (%d, %d, %d), got (%d, %d, %d)", first16, second16, second32, p1, p2, p3)
	}
	if p1, p2, p3 := ParseKey16_32_16(Key16_32_16(first16, second32, second16)); p1 != first16 || p2 != second32 || p3 != second16 {
		t.Errorf("16_32_16: expected (%d, %d, %d), got (%d, %d, %d)", first16, second32, second16, p1, p2, p3)
	}
}
