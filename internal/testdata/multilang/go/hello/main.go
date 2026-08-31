package main

import "fmt"

func message(name string) string {
	if name == "" {
		name = "world"
	}
	return fmt.Sprintf("hello %s", name)
}

func main() {
	fmt.Println(message("covutil"))
}
