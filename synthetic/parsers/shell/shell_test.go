package shell

import "testing"

func TestColonBuiltin(t *testing.T) {
	p := &Parser{}
	tests := []struct {
		line string
		want bool
	}{
		{":", true},
		{`: "${1:?missing}"`, true},
		{": ${FOO:=bar}", true},
		{":; echo hi", true},
		{": # noop", true},
		{":foo", false},
		{"# comment", false},
		{"", false},
	}

	for _, tc := range tests {
		if got := p.IsExecutable(tc.line); got != tc.want {
			t.Errorf("IsExecutable(%q) = %v, want %v", tc.line, got, tc.want)
		}
	}
}
