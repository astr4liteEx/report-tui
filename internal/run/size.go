package run

// Size is a PTY size in cells.
type Size struct {
	Rows int
	Cols int
}

// Valid reports whether both dimensions can be used for a PTY.
func (s Size) Valid() bool { return s.Rows > 0 && s.Cols > 0 }

func (s Size) normal() Size {
	if s.Rows < 1 {
		s.Rows = 1
	}
	if s.Cols < 1 {
		s.Cols = 1
	}
	return s
}
