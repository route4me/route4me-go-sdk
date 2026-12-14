package routing

import "encoding/json"

type Note struct {
	// ID accepts note_id and legacy note_it when decoding. The marshal key
	// remains note_it for compatibility with existing callers.
	ID                 int     `json:"note_it,omitempty"`
	RouteID            string  `json:"route_id,omitempty"`
	RouteDestinationID int     `json:"route_destination_id,omitempty"`
	UploadID           string  `json:"upload_id"`
	TimestampAdded     uint64  `json:"ts_added,omitempty"`
	Latitude           float64 `json:"lat"`
	Longitude          float64 `json:"lng"`
	ActivityType       string  `json:"activity_type"`
	Contents           string  `json:"contents"`
	UploadType         string  `json:"upload_type"`
	UploadURL          string  `json:"upload_url"`
	UploadExtension    string  `json:"upload_extension"`
	DeviceType         string  `json:"device_type"`
}

// UnmarshalJSON accepts the canonical note_id while retaining legacy note_it
// compatibility. When both keys are present, note_id takes precedence.
func (n *Note) UnmarshalJSON(data []byte) error {
	type noteJSON Note
	decoded := noteJSON(*n)
	wire := struct {
		*noteJSON
		CanonicalID json.RawMessage `json:"note_id"`
		LegacyID    json.RawMessage `json:"note_it"`
	}{noteJSON: &decoded}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	id := wire.CanonicalID
	if len(id) == 0 {
		id = wire.LegacyID
	}
	if len(id) != 0 {
		if err := json.Unmarshal(id, &decoded.ID); err != nil {
			return err
		}
	}
	*n = Note(decoded)
	return nil
}

type NoteQuery struct {
	RouteID      string           `http:"route_id"`
	AddressID    string           `http:"address_id"`
	Latitude     float64          `http:"dev_lat"`
	Longitude    float64          `http:"dev_lng"`
	DeviceType   string           `http:"device_type"`
	ActivityType StatusUpdateType `http:"strUpdateType"`
}

// AddressNoteOptions identifies a destination and the device posting its note.
// A nil coordinate is omitted. A non-nil coordinate is sent even at latitude
// zero (the equator) or longitude zero (the prime meridian).
type AddressNoteOptions struct {
	RouteID      string
	AddressID    string
	Latitude     *float64
	Longitude    *float64
	DeviceType   string
	ActivityType StatusUpdateType
	Attachment   *NoteAttachment
}

func (q *NoteQuery) noteOptions() AddressNoteOptions {
	options := AddressNoteOptions{
		RouteID: q.RouteID, AddressID: q.AddressID,
		DeviceType: q.DeviceType, ActivityType: q.ActivityType,
	}
	// Existing NoteQuery callers use zero to omit a coordinate.
	if q.Latitude != 0 {
		options.Latitude = &q.Latitude
	}
	if q.Longitude != 0 {
		options.Longitude = &q.Longitude
	}
	return options
}

type StatusUpdateType string

const (
	Pickup                      StatusUpdateType = "pickup"
	DropOff                     StatusUpdateType = "dropoff"
	NoAnswer                    StatusUpdateType = "noanswer"
	NotFound                    StatusUpdateType = "notfound"
	NotPaid                     StatusUpdateType = "notpaid"
	Paid                        StatusUpdateType = "paid"
	WrongDelivery               StatusUpdateType = "wrongdelivery"
	WrongAddressRecipient       StatusUpdateType = "wrongaddressrecipient"
	NotPresent                  StatusUpdateType = "notpresent"
	PartsMissing                StatusUpdateType = "parts_missing"
	ServiceRendered             StatusUpdateType = "service_rendered"
	FollowUp                    StatusUpdateType = "follow_up"
	LeftInformation             StatusUpdateType = "left_information"
	SpokeWithDecisionMaker      StatusUpdateType = "spoke_with_decision_maker"
	SpokeWithDecisionInfluencer StatusUpdateType = "spoke_with_decision_influencer"
	CompetitiveAccount          StatusUpdateType = "competitive_account"
	ScheduledFollowUpMeeting    StatusUpdateType = "scheduled_follow_up_meeting"
	ScheduledLunch              StatusUpdateType = "scheduled_lunch"
	ScheduledProductDemo        StatusUpdateType = "scheduled_product_demo"
	ScheduledClinicalDemo       StatusUpdateType = "scheduled_clinical_demo"
	NoOpportunity               StatusUpdateType = "no_opportunity"
)
