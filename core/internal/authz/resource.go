package authz

import contracts "github.com/Herrscherd/herrscher-contracts"

// SessionResource is the resource a command that acts on a session is judged on, whichever family it belongs to.
const SessionResource = contracts.Resource("session")
