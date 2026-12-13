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
