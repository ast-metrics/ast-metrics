package risk

import (
	pb "github.com/ast-metrics/ast-metrics/pb"
)

// RiskItem represents a detected risk with a simple readable structure for reporting
type RiskItem struct {
	ID       string  // stable identifier
	Title    string  // short human-readable title (English)
	Severity float64 // 0..1, higher is worse
	Details  string  // additional information (English)
	// Presentation keys let the report render the item in the configured
	// language without making the analysis depend on it.
	TitleKey      string         `json:"-"`
	DetailsKey    string         `json:"-"`
	DetailsParams map[string]any `json:"-"`
}

// Detector defines a simple risk detector interface
// A detector inspects a file (and optionally its classes) to produce zero or more RiskItem
// The logic must be simple and readable.
// Detectors should not mutate the file.
// Note: We intentionally do not change the protobuf schema; these risks are ephemeral for reporting.
type Detector interface {
	Name() string
	Detect(file *pb.File) []RiskItem
}
