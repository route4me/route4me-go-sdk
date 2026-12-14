package routing

type OptimizationParameters struct {
	ProblemID      string           `http:"optimization_problem_id" json:"-"`
	Reoptimize     bool             `http:"reoptimize" json:"-"`
	ShowDirections bool             `http:"show_directions" json:"-"`
	Parameters     *RouteParameters `json:"parameters,omitempty"`
	Addresses      []*Address       `json:"addresses,omitempty"`
}

// OptimizationUpdateOptions updates a v4 optimization problem. Nil flags are
// omitted from the query. Non-nil flags send 1 for true or 0 for false.
// Parameters and Addresses are sent in the JSON body.
type OptimizationUpdateOptions struct {
	ProblemID      string           `http:"optimization_problem_id" json:"-"`
	Reoptimize     *bool            `http:"reoptimize" json:"-"`
	ShowDirections *bool            `http:"show_directions" json:"-"`
	Parameters     *RouteParameters `json:"parameters,omitempty"`
	Addresses      []*Address       `json:"addresses,omitempty"`
}
