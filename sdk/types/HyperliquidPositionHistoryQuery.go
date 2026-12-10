package types

type HyperliquidPositionHistoryQuery struct {
	AccountID string `json:"accountId"`
	Limit *string `json:"limit,omitempty"`
	Before *string `json:"before,omitempty"`
}
