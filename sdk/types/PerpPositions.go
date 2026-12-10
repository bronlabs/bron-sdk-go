package types

type PerpPositions struct {
	AccountValue *string `json:"accountValue,omitempty"`
	Positions *[]PerpPosition `json:"positions,omitempty"`
	TotalMarginUsed *string `json:"totalMarginUsed,omitempty"`
	Withdrawable *string `json:"withdrawable,omitempty"`
}
