package covtree

import (
	"io"
	"os"
)

// readFile reads the entire contents of a file.
// This is used internally for reading coverage metadata and counter files.
func readFile(filename string) ([]byte, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}
	return data, nil
}

// openFile opens a file for reading and returns an io.ReadSeeker.
// This is used internally for reading coverage data files.
func openFile(filename string) (io.ReadSeekCloser, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	return file, nil
}
