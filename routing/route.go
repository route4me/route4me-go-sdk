package routing

import "encoding/json"

// OptimizationState identifies the current stage of an optimization problem.
type OptimizationState uint

const (
	Initial OptimizationState = iota + 1
	MatrixProcessing
	Optimizing
	Optimized
	Error
	ComputingDirections
)

// TrackingHistory contains a recorded position and its timing information.
type TrackingHistory struct {
	Speed     float64 `json:"s,omitempty"`
	Latitude  float64 `json:"lt,string,omitempty"`
	Longitude float64 `json:"lg,string,omitempty"`
	Direction int     `json:"d,omitempty"`
	// TODO: Check format.
	Timestamp         uint64 `json:"ts,string,omitempty"`
	FriendlyTimestamp string `json:"ts_friendly,omitempty"`
}

// UnmarshalJSON accepts speed as a JSON number or as the numeric string
// returned by the device history endpoint.
func (p *TrackingHistory) UnmarshalJSON(data []byte) error {
	type history TrackingHistory
	decoded := history(*p)
	wire := struct {
		*history
		Speed json.Number `json:"s"`
	}{history: &decoded}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	if wire.Speed != "" {
		speed, err := wire.Speed.Float64()
		if err != nil {
			return err
		}
		decoded.Speed = speed
	}
	*p = TrackingHistory(decoded)
	return nil
}

// DataObject contains an optimization response and its route data.
type DataObject struct {
	ProblemID        string            `json:"optimization_problem_id,omitempty"`
	State            OptimizationState `json:"state,omitempty"`
	UserErrors       []string          `json:"user_errors,omitempty"`
	SentToBackground bool              `json:"sent_to_background,omitempty"`
	Parameters       RouteParameters   `json:"parameters,omitempty"`
	Addresses        []Address         `json:"addresses,omitempty"`
	Routes           []Route           `json:"routes,omitempty"`
	Links            Links             `json:"links,omitempty"`
	TrackingHistory  []TrackingHistory `json:"tracking_history,omitempty"`
}

// Route contains route details and the associated optimization data.
type Route struct {
	DataObject
	ID                        string  `json:"route_id,omitempty" http:"route_id"`
	OptimalPosition           bool    `json:"optimal_position,omitempty"`
	MemberID                  uint64  `json:"member_id,omitempty" http:"member_id"`
	MemberEmail               string  `json:"member_email,omitempty"`
	VehicleAlias              string  `json:"vehicle_alias,omitempty"`
	DriverAlias               string  `json:"driver_alias,omitempty"`
	RouteCost                 float64 `json:"route_cost,omitempty"`
	RouteRevenue              float64 `json:"route_revenue,omitempty"`
	NetRevenuePerDistanceUnit float64 `json:"net_revenue_per_distance_unit,omitempty"`
	CreatedTimestamp          uint64  `json:"created_timestamp,omitempty"`
	Mpg                       float64 `json:"mpg,omitempty"`
	TripDistance              float64 `json:"trip_distance,omitempty"`
	GasPrice                  float64 `json:"gas_price,omitempty"`
	RouteDurationSec          int     `json:"route_distance_sec,omitempty"`
}

// Links contains references associated with a route or optimization.
type Links struct {
	Route                 string `json:",omitempty"`
	View                  string `json:"view,omitempty"`
	OptimizationProblemID string `json:"optimization_problem_id,omitempty"`
}

// Optimize selects the objective used for route optimization.
type Optimize string

const (
	Distance        Optimize = "Distance"
	Time            Optimize = "Time"
	TimeWithTraffic Optimize = "TimeWithTraffic"
)

// TravelMode selects the mode of travel used for directions.
type TravelMode string

const (
	Driving  TravelMode = "Driving"
	Walking  TravelMode = "Walking"
	Trucking TravelMode = "Trucking"
)

// PathOutput selects whether route path points are included in a response.
type PathOutput string

const (
	None   PathOutput = "None"
	Points PathOutput = "Points"
)

// RouteQuery selects routes, response details, and route update options.
type RouteQuery struct {
	// ID identifies the route.
	ID string `http:"route_id"`
	// Directions requests directions and the route path.
	Directions bool `http:"directions"`
	// PathOutput selects no path output or path points.
	PathOutput PathOutput `http:"route_path_output"`
	// TravelMode selects the mode of travel used for directions.
	TravelMode TravelMode `http:"travel_mode"`
	// DeviceTrackingHistory requests route tracking data in the response.
	DeviceTrackingHistory bool `http:"device_tracking_history"`
	// Limit is the maximum number of routes returned per listing response.
	Limit uint `http:"limit"`
	// Offset selects the start of a route listing page; add Limit for the next page.
	Offset uint `http:"offset"`
	// Original requests addresses and directions in the original optimization order.
	Original bool `http:"original"`
	// Notes requests route and stop notes, including available timing and location data.
	Notes bool `http:"notes"`
	// Query is the search query.
	Query string `http:"query"`
	// Reoptimize requests optimization of the route being updated.
	Reoptimize bool `http:"reoptimize"`
	// RecomputeDirections requests recalculation of route directions.
	RecomputeDirections bool `http:"recompute_directions"`
	// Parameters contains route parameters to update. An update can create new
	// destinations, so existing route_destination_id values may not be preserved.
	Parameters RouteParameters `json:"parameters,omitempty"`
}
