package coordination

// View is where a session stands in a coordination: its role, its lead, and for a lead the reports received out of the ones
// expected. Complete tells that every expected worker reported.
type View struct {
	Role     string
	Lead     string
	Reported int
	Expected int
	Complete bool
}

// View returns where a session stands, and whether it takes part in a coordination at all.
func (c *Coordinator) View(name string) (View, bool) {
	if join, leads := c.cohorts.join(name); leads {
		return View{
			Role:     roleLead,
			Lead:     name,
			Reported: join.done,
			Expected: join.expected,
			Complete: join.expected > 0 && join.done >= join.expected,
		}, true
	}
	session, found := c.find(name)
	if !found || session.Parent == "" {
		return View{}, false
	}
	return View{Role: roleWorker, Lead: session.Parent}, true
}
