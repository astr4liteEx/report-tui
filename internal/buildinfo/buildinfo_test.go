package buildinfo

import "testing"

func TestVersionCompareAndRequirements(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v0.3.0", "0.3.0", 0},
		{"0.3.1", "0.3.0", 1},
		{"0.9", "0.10.0", -1},
		{"1.0.0-rc1", "1.0.0", 0},
	}
	for _, c := range cases {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
	ok, err := Satisfies(">=0.3.0 <1.0.0", "v0.3.0")
	if err != nil || !ok {
		t.Fatalf("range: %v %v", ok, err)
	}
	if ok, _ := Satisfies(">=0.4.0", "v0.3.0"); ok {
		t.Fatal("a newer requirement matched")
	}
	if _, err := Satisfies("", "v0.3.0"); err == nil {
		t.Fatal("an empty requirement was accepted")
	}
	if _, err := Satisfies("~0.3", "v0.3.0"); err == nil {
		t.Fatal("an unknown operator was accepted")
	}
}
