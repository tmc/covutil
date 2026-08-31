// Package defaults provides the built-in parser set.
package defaults

import (
	"github.com/tmc/covutil/synthetic/parsers"
	"github.com/tmc/covutil/synthetic/parsers/bash"
	"github.com/tmc/covutil/synthetic/parsers/ecmascript"
	"github.com/tmc/covutil/synthetic/parsers/golang"
	"github.com/tmc/covutil/synthetic/parsers/gotemplate"
	"github.com/tmc/covutil/synthetic/parsers/python"
	"github.com/tmc/covutil/synthetic/parsers/scripttest"
	"github.com/tmc/covutil/synthetic/parsers/shell"
)

// NewRegistry returns a registry populated with all built-in parsers.
func NewRegistry() *parsers.Registry {
	r := parsers.NewRegistry()
	_ = Register(r)
	return r
}

// Register registers all built-in parsers with r.
func Register(r *parsers.Registry) error {
	for _, p := range []parsers.Parser{
		&bash.Parser{},
		&shell.Parser{},
		&golang.Parser{},
		&ecmascript.JavaScript{},
		&ecmascript.TypeScript{},
		&python.Parser{},
		&gotemplate.Parser{},
		&scripttest.Parser{},
	} {
		if err := r.Register(p); err != nil {
			return err
		}
	}
	return nil
}
