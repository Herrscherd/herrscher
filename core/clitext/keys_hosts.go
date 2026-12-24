package clitext

// Keys of the alternatives offered when a host is full.
const (
	HostsAlternatives        = "cli.hosts.alternatives"
	HostsAlternativesNone    = "cli.hosts.alternatives_none"
	HostsClone               = "cli.hosts.clone"
	HostsOfferCommand        = "cli.hosts.offer_command"
	HostsOfferCommandProject = "cli.hosts.offer_command_project"
	HostsOfferFree           = "cli.hosts.offer_free"
	HostsOfferUnlimited      = "cli.hosts.offer_unlimited"
)

func hostsKeys() map[Key][]string {
	return map[Key][]string{
		HostsAlternatives:        {ParamOffers},
		HostsAlternativesNone:    nil,
		HostsClone:               {ParamHost, ParamProject},
		HostsOfferCommand:        {ParamHost, ParamSession},
		HostsOfferCommandProject: {ParamHost, ParamProject, ParamSession},
		HostsOfferFree:           {ParamCommand, ParamCount},
		HostsOfferUnlimited:      {ParamCommand},
	}
}
