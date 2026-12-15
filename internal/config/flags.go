package config

import (
	"flag"
	"fmt"
)

type explicitFlags struct {
	values map[string]string
}

func captureExplicitFlags(fs *flag.FlagSet) explicitFlags {
	values := make(map[string]string)
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "c" || f.Name == "config" {
			return
		}
		values[f.Name] = f.Value.String()
	})

	return explicitFlags{values: values}
}

func (f explicitFlags) restore(fs *flag.FlagSet) error {
	for name, value := range f.values {
		if err := fs.Set(name, value); err != nil {
			return fmt.Errorf("restore flag %q: %w", name, err)
		}
	}

	return nil
}
