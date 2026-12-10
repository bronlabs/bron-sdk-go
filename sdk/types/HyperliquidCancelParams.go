package types

type HyperliquidCancelParams struct {
	Cloids *[]string `json:"cloids,omitempty"`
	OrderIDs *[]string `json:"orderIds,omitempty"`
	OrderTransactionID *string `json:"orderTransactionId,omitempty"`
}
