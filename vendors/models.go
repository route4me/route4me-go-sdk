package vendors

import (
	"encoding/json"

	"github.com/route4me/route4me-go-sdk"
)

// Vendor describes an entry in the OA vendor directory.
type Vendor struct {
	ID           uint64          `json:"id"`
	Name         string          `json:"name"`
	Title        string          `json:"title,omitempty"`
	Slug         string          `json:"slug,omitempty"`
	CreatedAt    string          `json:"created_at,omitempty"`
	UpdatedAt    string          `json:"updated_at,omitempty"`
	WebsiteURL   string          `json:"website_url,omitempty"`
	IconURL      string          `json:"icon_url,omitempty"`
	LogoURL      string          `json:"logo_url,omitempty"`
	Size         string          `json:"size,omitempty"`
	Credentials  []Credential    `json:"credentials,omitempty"`
	// Status flags accept the directory's numeric 0/1 and JSON boolean values.
	IsReadOnly   route4me.Bool   `json:"is_readonly,omitempty"`
	IsIntegrated route4me.Bool   `json:"is_integrated"`
	IsEnabled    route4me.Bool   `json:"is_enabled,omitempty"`
	// Icon and Hint retain nullable metadata without assuming a non-null shape.
	Icon json.RawMessage `json:"icon,omitempty"`
	Hint json.RawMessage `json:"hint,omitempty"`
}

// Credential describes the metadata for a vendor credential field.
type Credential struct {
	Name       string `json:"name"`
	IsRequired bool   `json:"is_required"`
	// Default retains the nullable default supplied by the vendor directory.
	Default json.RawMessage `json:"default"`
}
