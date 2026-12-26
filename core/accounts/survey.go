package accounts

import (
	"context"
	"errors"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/accountlist"
	"github.com/Herrscherd/herrscher/core/declaration"
)

// StatusLimit bounds the status check of one account.
const StatusLimit = 10 * time.Second

// StateOf returns the login state of the vendor CLI under env, unknown when the CLI does not say it within StatusLimit.
func StateOf(ctx context.Context, run Runner, vendor string, env map[string]string) accountlist.State {
	state, _ := stateAndLogin(ctx, run, vendor, env)
	return state
}

func stateAndLogin(ctx context.Context, run Runner, vendor string, env map[string]string) (accountlist.State, string) {
	ctx, cancel := context.WithTimeout(ctx, StatusLimit)
	defer cancel()
	status, err := Status(ctx, run, vendor, env)
	switch {
	case err != nil:
		return accountlist.Unknown, ""
	case status.Connected:
		return accountlist.Connected, status.Login
	}
	return accountlist.Disconnected, ""
}

// Survey lists the native login of each vendor then every stored profile, and reads their states side by side.
func (s Store) Survey(ctx context.Context, run Runner) (accountlist.List, error) {
	profiles, err := s.List()
	if err != nil {
		return nil, err
	}
	var listed accountlist.List
	var environments []map[string]string
	for _, vendor := range declaration.ProfileKinds() {
		listed = append(listed, accountlist.Account{Vendor: vendor, Name: contracts.NativeProfile})
		environments = append(environments, nil)
	}
	for _, profile := range profiles {
		env, envErr := declaration.ProfileEnv(profile.Vendor, profile.Dir)
		if envErr != nil {
			continue
		}
		listed = append(listed, accountlist.Account{Vendor: profile.Vendor, Name: profile.Name, Default: profile.Default, Label: profile.Label})
		environments = append(environments, env)
	}
	var reading sync.WaitGroup
	for index := range listed {
		reading.Go(func() {
			listed[index].State, listed[index].Login = stateAndLogin(ctx, run, listed[index].Vendor, environments[index])
		})
	}
	reading.Wait()
	return listed, nil
}

// OpenForLogin returns the directory to log an account in: a new profile, or an existing one whose vendor CLI says it is not connected.
func (s Store) OpenForLogin(ctx context.Context, run Runner, vendor string, name contracts.ProfileName) (string, error) {
	created, err := s.Create(vendor, name)
	if !errors.Is(err, ErrExists) {
		return created, err
	}
	dir, dirErr := s.Dir(vendor, name)
	if dirErr != nil {
		return "", dirErr
	}
	env, envErr := declaration.ProfileEnv(vendor, dir)
	if envErr != nil {
		return "", envErr
	}
	if StateOf(ctx, run, vendor, env) != accountlist.Disconnected {
		return "", err
	}
	return dir, nil
}
