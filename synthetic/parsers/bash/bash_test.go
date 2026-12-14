package bash

import "testing"

func TestParseScriptArithmeticCommands(t *testing.T) {
	script := `#!/bin/bash
set -euo pipefail
(( amt = $1 ))
((i++))
(( mask = 1 << 4 ))
echo "$amt $i $mask"
`
	p := &Parser{}
	cmds := p.ParseScript(script)

	for _, line := range []int{2, 3, 4, 5, 6} {
		if _, ok := cmds[line]; !ok {
			t.Errorf("line %d not recognized as executable command (got %v)", line, cmds)
		}
	}
	if _, ok := cmds[1]; ok {
		t.Errorf("shebang line 1 should not be executable")
	}
}

func TestColonBuiltin(t *testing.T) {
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
	}

	for _, traceable := range []bool{false, true} {
		p := &Parser{TraceableOnly: traceable}
		for _, tc := range tests {
			if got := p.IsExecutable(tc.line); got != tc.want {
				t.Errorf("TraceableOnly=%v IsExecutable(%q) = %v, want %v", traceable, tc.line, got, tc.want)
			}
		}
	}
}

func TestTraceableOnly(t *testing.T) {
	tests := []struct {
		line         string
		wantDefault  bool
		wantTraceable bool
	}{
		{"else", true, false},
		{"fi", true, false},
		{"do", true, false},
		{"done", true, false},
		{"esac", true, false},
		{"then", true, false},
		{"}", true, false},
		{"foo() {", true, false},
		{"foo () {", true, false},
		{"function foo {", true, false},
		{"function foo() {", true, false},
		{"function foo", true, false},
		{`if [[ "$1" == "ok" ]]; then`, true, true},
		{`elif [[ "$1" == "alt" ]]; then`, true, true},
		{`for x in a b; do`, true, true},
		{`while true; do`, true, true},
		{`case "$1" in`, true, true},
		{`: "${1:?missing}"`, true, true},
		{`echo "hello"`, true, true},
		{`x=1`, true, true},
	}

	def := &Parser{}
	tr := &Parser{TraceableOnly: true}
	for _, tc := range tests {
		if got := def.IsExecutable(tc.line); got != tc.wantDefault {
			t.Errorf("default IsExecutable(%q) = %v, want %v", tc.line, got, tc.wantDefault)
		}
		if got := tr.IsExecutable(tc.line); got != tc.wantTraceable {
			t.Errorf("TraceableOnly IsExecutable(%q) = %v, want %v", tc.line, got, tc.wantTraceable)
		}
	}
}

func TestTraceableOnlyIfElseScript(t *testing.T) {
	script := `#!/bin/bash
set -euo pipefail
: "${1:?missing arg}"
helper() {
    echo "in helper"
}
if [[ "$1" == "yes" ]]; then
    helper
else
    echo "no"
fi
`
	p := &Parser{TraceableOnly: true}
	cmds := p.ParseScript(script)

	wantLines := map[int]bool{
		2:  true, // set -euo pipefail
		3:  true, // : "${1:?missing arg}"
		5:  true, // echo "in helper"
		7:  true, // if [[ "$1" == "yes" ]]; then
		8:  true, // helper
		10: true, // echo "no"
	}
	for line := range wantLines {
		if _, ok := cmds[line]; !ok {
			t.Errorf("expected traceable line %d in commands, got %v", line, cmds)
		}
	}
	for line := range cmds {
		if !wantLines[line] {
			t.Errorf("unexpected untraceable line %d (%q) in commands", line, cmds[line])
		}
	}
}
