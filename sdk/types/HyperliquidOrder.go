package types

type HyperliquidOrder struct {
	Embedded *HyperliquidOrderEmbedded `json:"_embedded,omitempty"`
	AccountID *string `json:"accountId,omitempty"`
	AvgFillPrice *string `json:"avgFillPrice,omitempty"`
	Cloid *string `json:"cloid,omitempty"`
	CreatedAt *string `json:"createdAt,omitempty"`
	FailureDescription *string `json:"failureDescription,omitempty"`
	FailureReason *string `json:"failureReason,omitempty"`
	FilledSize *string `json:"filledSize,omitempty"`
	HyperliquidOrderID *string `json:"hyperliquidOrderId,omitempty"`
	ID *string `json:"id,omitempty"`
	IsBuy *bool `json:"isBuy,omitempty"`
	IsReduceOnly *bool `json:"isReduceOnly,omitempty"`
	OrderType *HyperliquidOrderType `json:"orderType,omitempty"`
	ParentOrderID *string `json:"parentOrderId,omitempty"`
	Price *string `json:"price,omitempty"`
	Size *string `json:"size,omitempty"`
	SlippageTolerance *string `json:"slippageTolerance,omitempty"`
	Source *HyperliquidOrderSource `json:"source,omitempty"`
	Status *HyperliquidOrderStatus `json:"status,omitempty"`
	Symbol *string `json:"symbol,omitempty"`
	TimeInForce *HyperliquidTimeInForce `json:"timeInForce,omitempty"`
	TransactionID *string `json:"transactionId,omitempty"`
	TriggerPrice *string `json:"triggerPrice,omitempty"`
	UpdatedAt *string `json:"updatedAt,omitempty"`
	WorkspaceID *string `json:"workspaceId,omitempty"`
}
