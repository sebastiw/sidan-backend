package models

// TopStatistic is one row of a top list: a signature (e.g. "#123")
// and its count.
type TopStatistic struct {
	Sig   string `json:"sig"`
	Count int64  `json:"count"`
}
