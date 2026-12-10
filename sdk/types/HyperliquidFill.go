package types

type HyperliquidFill struct {
	ClosedPnl *string `json:"closedPnl,omitempty"`
	Fee *string `json:"fee,omitempty"`
	FilledAt *string `json:"filledAt,omitempty"`
	ID *string `json:"id,omitempty"`
	IsBuy *bool `json:"isBuy,omitempty"`
	OrderID *string `json:"orderId,omitempty"`
	Price *string `json:"price,omitempty"`
	Size *string `json:"size,omitempty"`
	Symbol *string `json:"symbol,omitempty"`
}
