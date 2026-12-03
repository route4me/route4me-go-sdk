package algos

import "encoding/json"

// Algorithm describes an entry in the system algorithm directory.
type Algorithm struct {
	ID            string                     `json:"algo_id"`
	Name          string                     `json:"algo_name"`
	Parameters    map[string]json.RawMessage `json:"algo_params"`
	CreatedAt     int64                      `json:"created_at"`
	DetectionType int64                      `json:"detection_type"`
}
