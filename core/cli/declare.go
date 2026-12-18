package cli

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// TreeName parses text as the name of a command tree node, and records in failures the refusal of an invalid one.
func TreeName(text string, failures *[]error) contracts.Name {
	name, err := contracts.ParseName(text)
	if err != nil {
		*failures = append(*failures, err)
	}
	return name
}

// Declared collects the commands of one declaration block and the errors of the refused ones.
type Declared struct {
	cmds []contracts.Cmd
	errs []error
}

// Add keeps cmd when err is nil, and records err otherwise.
func (d *Declared) Add(cmd contracts.Cmd, err error) {
	if err != nil {
		d.errs = append(d.errs, err)
		return
	}
	d.cmds = append(d.cmds, cmd)
}

// All keeps every command of cmds when err is nil, and records err otherwise.
func (d *Declared) All(cmds []contracts.Cmd, err error) {
	if err != nil {
		d.errs = append(d.errs, err)
		return
	}
	d.Extend(cmds)
}

// Result returns the kept commands and the joined refusals, nil when there are none.
func (d *Declared) Result() ([]contracts.Cmd, error) {
	return d.cmds, errors.Join(d.errs...)
}

// Extend keeps every command of cmds, which the caller has already declared without error.
func (d *Declared) Extend(cmds []contracts.Cmd) {
	d.cmds = append(d.cmds, cmds...)
}

// AddTo registers the kept commands in reg, and returns the first refusal of either kind.
func (d *Declared) AddTo(reg *Registry) error {
	cmds, err := d.Result()
	if err != nil {
		return err
	}
	for index := range cmds {
		if err := reg.Add(cmds[index]); err != nil {
			return err
		}
	}
	return nil
}
