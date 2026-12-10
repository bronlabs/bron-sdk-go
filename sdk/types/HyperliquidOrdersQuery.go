package types

type HyperliquidOrdersQuery struct {
	AccountID string `json:"accountId"`
	TransactionID *string `json:"transactionId,omitempty"`
	Cloid *string `json:"cloid,omitempty"`
	Limit *string `json:"limit,omitempty"`
}
