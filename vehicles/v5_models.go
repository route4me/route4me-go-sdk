package vehicles

// V5VehicleQuery filters the non-paginated v5 vehicle list. Show accepts active
// (the API default), all, pending, or deleted. Empty fields use API defaults.
type V5VehicleQuery struct {
	Show        string `http:"show"`
	SearchQuery string `http:"search_query"`
}

// V5Vehicle is the vehicle request and response resource documented by API v5.
// Optional pointers distinguish omitted fields from explicit zero, false, or
// empty values. The legacy Vehicle type retains its separate field types.
type V5Vehicle struct {
	ID                            string   `json:"vehicle_id,omitempty"`
	MemberID                      *int64   `json:"member_id,omitempty"`
	IsDeleted                     *bool    `json:"is_deleted,omitempty"`
	Alias                         *string  `json:"vehicle_alias,omitempty"`
	VIN                           *string  `json:"vehicle_vin,omitempty"`
	RegStateID                    *int64   `json:"vehicle_reg_state_id,omitempty"`
	RegCountryID                  *int64   `json:"vehicle_reg_country_id,omitempty"`
	LicensePlate                  *string  `json:"vehicle_license_plate,omitempty"`
	TypeID                        *int64   `json:"vehicle_type_id,omitempty"`
	TimestampAdded                *string  `json:"timestamp_added,omitempty"`
	Make                          *string  `json:"vehicle_make,omitempty"`
	ModelYear                     *int     `json:"vehicle_model_year,omitempty"`
	Model                         *string  `json:"vehicle_model,omitempty"`
	YearAcquired                  *int     `json:"vehicle_year_acquired,omitempty"`
	CostNew                       *float64 `json:"vehicle_cost_new,omitempty"`
	PurchasedNew                  *bool    `json:"purchased_new,omitempty"`
	LicenseStartDate              *string  `json:"license_start_date,omitempty"`
	LicenseEndDate                *string  `json:"license_end_date,omitempty"`
	IsOperational                 *bool    `json:"is_operational,omitempty"`
	FuelType                      *string  `json:"fuel_type,omitempty"`
	ExternalTelematicsVehicleID   *int64   `json:"external_telematics_vehicle_id,omitempty"`
	TimestampRemoved              *int64   `json:"timestamp_removed,omitempty"`
	ProfileID                     *string  `json:"vehicle_profile_id,omitempty"`
	FuelConsumptionCity           *float64 `json:"fuel_consumption_city,omitempty"`
	FuelConsumptionHighway        *float64 `json:"fuel_consumption_highway,omitempty"`
	FuelConsumptionCityUnits      *string  `json:"fuel_consumption_city_units,omitempty"`
	FuelConsumptionHighwayUnits   *string  `json:"fuel_consumption_highway_units,omitempty"`
	MPGCity                       *float64 `json:"mpg_city,omitempty"`
	MPGHighway                    *float64 `json:"mpg_highway,omitempty"`
	FuelConsumptionCityUFValue    *string  `json:"fuel_consumption_city_uf_value,omitempty"`
	FuelConsumptionHighwayUFValue *string  `json:"fuel_consumption_highway_uf_value,omitempty"`
}
