package huid

import "testing"

func TestParseGramsAndRupees(t *testing.T) {
	ok := []struct {
		in    string
		grams bool
		want  int64
	}{
		{"12.5", true, 12500}, {"12.500", true, 12500}, {"0.999", true, 999}, {"1250.5", true, 1250500},
		{"75", false, 7500}, {"75.5", false, 7550}, {"1,00,000", false, 10000000}, {"100,000", false, 10000000},
		{"10,000", false, 1000000}, {".5", false, 50},
	}
	for _, c := range ok {
		var got int64
		var err error
		if c.grams {
			got, err = ParseGrams(c.in)
		} else {
			got, err = ParseRupees(c.in)
		}
		if err != nil || got != c.want {
			t.Errorf("%q: got %d, %v; want %d", c.in, got, err, c.want)
		}
	}
	// Trap 25: a decimal comma, a misplaced group, too many places.
	for _, in := range []string{"1,5", "1,00,00", "80,50", "12.5005", "1.2.3", "-3", "abc", "", "1,0000", "12,5.5", "3,240", "1,250.5"} {
		if _, err := ParseGrams(in); err == nil {
			t.Errorf("ParseGrams(%q) accepted", in)
		}
	}
	for _, in := range []string{"1,5", "1,00,00", "80,50", "1,0000"} {
		if _, err := ParseRupees(in); err == nil {
			t.Errorf("ParseRupees(%q) accepted", in)
		}
	}
	if _, err := ParseRupees("75.555"); err == nil {
		t.Error("three decimal places of a rupee accepted")
	}
}

func TestFormat(t *testing.T) {
	if got := Grams(10235); got != "10.235 g" {
		t.Error(got)
	}
	if got := Rupees(1234567890); got != "Rs 1,23,45,678.90" {
		t.Error(got)
	}
	if got := Rupees(20000); got != "Rs 200.00" {
		t.Error(got)
	}
}

func TestHUIDShape(t *testing.T) {
	if h, err := CheckHUID(" ab 12-34 "); err != nil || h != "AB1234" {
		t.Errorf("got %q %v", h, err)
	}
	for _, bad := range []string{"AB123", "AB12345", "AB12*4", ""} {
		if _, err := CheckHUID(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if LookAlike("AB1O23") != LookAlike("A81023") {
		t.Error("look-alikes not folded together")
	}
	if KeyOf("B-101") != KeyOf("b 101") {
		t.Error("tags typed two ways not matched")
	}
}

func TestCheckDate(t *testing.T) {
	if d, _ := CheckDate("", "2026-12-29"); d != "2026-12-29" {
		t.Error("blank is not today")
	}
	if _, err := CheckDate("2026-12-30", "2026-12-29"); err == nil {
		t.Error("future date accepted")
	}
	if _, err := CheckDate("29/12/2026", "2026-12-29"); err == nil {
		t.Error("wrong format accepted")
	}
}
