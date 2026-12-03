package routing

// AlgorithmType selects the algorithm used for optimization.
type AlgorithmType uint

const (
	// TSP selects a single-depot, single-driver route.
	TSP AlgorithmType = iota + 1
	// VRP selects multiple drivers at one depot without time windows or capacities.
	VRP
	// CVRP_TW_SD selects multiple drivers at one depot with capacities and time windows.
	CVRP_TW_SD
	// CVRP_TW_MD selects multiple depots and drivers with capacities and time windows.
	CVRP_TW_MD
	// TSP_TW selects one depot and driver with time windows.
	TSP_TW
	// TSP_TW_CR selects one depot and driver with time windows and continuous optimization.
	TSP_TW_CR
	// BBCVRP shifts addresses between routes over time on a recurring schedule.
	BBCVRP
)

// Metric selects the method used to compute distances.
type Metric uint

const (
	// Euclidean measures distance as a straight line.
	Euclidean = iota + 1
	// Manhattan measures distance using taxicab geometry.
	Manhattan
	// Geodesic measures distance using an approximation of the earth's curvature.
	Geodesic
	// Matrix measures distance along the road network.
	Matrix
	// Exact2D measures two-dimensional rectilinear distance.
	Exact2D
)

// DeviceType identifies the type of device making a request.
type DeviceType string

const (
	Web           = "web"
	IPhone        = "iphone"
	IPad          = "ipad"
	AndroidPhone  = "android_phone"
	AndroidTablet = "android_tablet"
)

// OptimizationQuality selects the tradeoff between optimization speed and quality.
type OptimizationQuality uint

const (
	// Fast prioritizes generating routes quickly.
	Fast OptimizationQuality = iota + 1
	// GoodLooking prioritizes routes that look better on a map.
	GoodLooking
	// Best prioritizes shorter and quicker routes.
	Best
)

// DistanceUnit selects the unit used for distance measurements.
type DistanceUnit string

const (
	Kilometers DistanceUnit = "km"
	Miles      DistanceUnit = "mi"
)

// RouteParameters configures a route optimization request.
type RouteParameters struct {
	// IsUpload identifies requests originating from a file upload for analytics.
	IsUpload bool `json:"is_upload,omitempty"`

	// RT requests a round trip.
	RT bool `json:"rt,omitempty"`

	// DisableOptimization prevents the optimization engine from resequencing stops.
	DisableOptimization bool `json:"disable_optimization,omitempty"`

	// Name is the route name used in searches and displayed on mobile devices.
	Name string `json:"route_name,omitempty"`

	// RouteDate is the route start date as a UTC Unix timestamp in seconds.
	RouteDate int64 `json:"route_date,omitempty"`

	// RouteTime is the offset in seconds from RouteDate; 9 AM is 9 * 60 * 60.
	RouteTime int `json:"route_time,omitempty"`

	Optimize Optimize `json:"optimize,omitempty"`

	// LockLast fixes the final destination when RT is false.
	LockLast bool `json:"lock_last,omitempty"`

	VehicleCapacity float64 `json:"vehicle_capacity,omitempty"`

	VehicleMaxDistanceMI float64 `json:"vehicle_max_distance_mi,omitempty"`

	DistanceUnit DistanceUnit `json:"distance_unit,omitempty"`

	TravelMode TravelMode `json:"travel_mode,omitempty"`

	Avoid string `json:"avoid,omitempty"`

	VehicleID string `json:"vehicle_id,omitempty"`

	// DevLatitude is the latitude of the device making the request.
	DevLatitude float64 `json:"dev_lat,omitempty"`

	// DevLongitude is the longitude of the device making the request.
	DevLongitude float64 `json:"dev_lng,omitempty"`

	// RouteMaxDuration limits generated route duration for multiple-driver algorithms.
	// The optimizer can split routes to satisfy the limit or leave addresses unrouted
	// if the maximum number of drivers is exceeded.
	RouteMaxDuration int64 `json:"route_max_duration,omitempty"`

	// RouteEmail is the email address to notify when optimization finishes.
	RouteEmail string `json:"route_email,omitempty"`

	// RouteType identifies the type of route being created.
	RouteType string `json:"route_type,omitempty"`

	// StoreRoute requests storage of the route.
	StoreRoute bool `json:"store_route,omitempty"`

	Metric Metric `json:"metric,omitempty"`

	// AlgorithmType selects the algorithm used to optimize the route.
	AlgorithmType AlgorithmType `json:"algorithm_type,omitempty"`

	// MemberID identifies the Route4Me member assigned to the route.
	MemberID uint64 `json:"member_id,omitempty"`

	// IP is the IP address of the remote user making the optimization request.
	IP int64 `json:"ip,omitempty"`

	// DM selects the distance calculation method: 1 for default routing,
	// 3 for the traffic engine, or 6 for trucking. Values 2, 4, and 5 are deprecated.
	DM int `json:"dm,omitempty"`

	// Dirm selects the directions method: 1 for default navigation or 3 for trucking.
	// Values 2 and 4 are deprecated.
	Dirm int `json:"dirm,omitempty"`

	Parts int `json:"parts,omitempty"`

	// DeviceType identifies the type of device making the request.
	DeviceType DeviceType `json:"device_type,omitempty"`

	// HasTrailer requests trucking directions that avoid roads prohibiting trailers.
	HasTrailer bool `json:"has_trailer,omitempty"`

	// TrailerWeightT specifies the trailer weight in tons for trucking directions.
	TrailerWeightT float64 `json:"trailer_weight_t,omitempty"`

	LimitedWeightT float64 `json:"limited_weight_t,omitempty"`

	// WeightPerAxleT specifies the weight per axle in tons for trucking directions.
	WeightPerAxleT float64 `json:"weight_per_axle_t,omitempty"`

	// TruckHeightMeters specifies the truck height for trucking directions.
	TruckHeightMeters int `json:"truck_height_meters,omitempty"`

	// TruckWidthMeters specifies the truck width for trucking directions.
	TruckWidthMeters int `json:"truck_width_meters,omitempty"`

	// TruckLengthMeters specifies the truck length for trucking directions.
	TruckLengthMeters int `json:"truck_length_meters,omitempty"`

	// MinTourSize is the minimum number of stops per generated subroute.
	MinTourSize int `json:"min_tour_size,omitempty"`

	// MaxTourSize is the maximum number of stops per generated subroute.
	MaxTourSize int `json:"max_tour_size,omitempty"`

	OptimizationQuality OptimizationQuality `json:"optimization_quality,omitempty"`
}
