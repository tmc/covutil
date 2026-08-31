package ecmascript

import "testing"

func TestTypeScriptParserExecutableLines(t *testing.T) {
	parser := &TypeScript{}
	source := `import { readFile } from "node:fs/promises";
export type User = { name: string };
export async function loadUser(id: number): Promise<User> {
  const raw = await readFile(String(id));
  if (raw.length === 0) {
    throw new Error("empty");
  }
  return JSON.parse(String(raw)) as User;
}

class Greeter {
  message(user: User): string {
    return user.name;
  }
}`

	commands := parser.ParseScript(source)
	for _, line := range []int{1, 2, 3, 4, 5, 6, 8, 11, 13} {
		if commands[line] == "" {
			t.Fatalf("line %d was not classified executable", line)
		}
	}
}

func TestJavaScriptParserExecutableLines(t *testing.T) {
	parser := &JavaScript{}
	source := `import value from "./value.js";
export function main() {
  let count = 0;
  count++;
  if (value.ready) {
    return value.run();
  }
}

main();`

	commands := parser.ParseScript(source)
	for _, line := range []int{1, 2, 3, 4, 5, 6, 10} {
		if commands[line] == "" {
			t.Fatalf("line %d was not classified executable", line)
		}
	}
}
