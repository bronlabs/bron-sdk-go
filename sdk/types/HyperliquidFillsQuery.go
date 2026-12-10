package types

type HyperliquidFillsQuery struct {
	AccountID string `json:"accountId"`
	OrderID *string `json:"orderId,omitempty"`
	Limit *string `json:"limit,omitempty"`
	Before *string `json:"before,omitempty"`
}
