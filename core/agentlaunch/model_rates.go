package agentlaunch

import (
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/usage"
)

func ratesPerUnit(perToken usage.Rates) modelcatalog.Rates {
	return modelcatalog.Rates{
		Input:      modelcatalog.PricePerUnit(perToken.In),
		Output:     modelcatalog.PricePerUnit(perToken.Out),
		CacheRead:  modelcatalog.PricePerUnit(perToken.CacheRead),
		CacheWrite: modelcatalog.PricePerUnit(perToken.CacheWrite),
	}
}
