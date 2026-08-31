package golang

import "testing"

func TestParserExecutableLines(t *testing.T) {
	parser := &Parser{}
	source := `package main

import "fmt"

func main() {
  name := "covutil"
  if name == "" {
    name = "world"
  }
  fmt.Println(name)
}`

	commands := parser.ParseScript(source)
	for _, line := range []int{3, 5, 6, 7, 8, 10} {
		if commands[line] == "" {
			t.Fatalf("line %d was not classified executable", line)
		}
	}
}
