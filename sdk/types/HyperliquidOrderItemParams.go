package types

type HyperliquidOrderItemParams struct {
	Cloid *string `json:"cloid,omitempty"`
	IsBuy bool `json:"isBuy"`
	IsReduceOnly *bool `json:"isReduceOnly,omitempty"`
	LimitPrice *string `json:"limitPrice,omitempty"`
	OrderType HyperliquidOrderType `json:"orderType"`
	Size string `json:"size"`
	SlippageTolerance *string `json:"slippageTolerance,omitempty"`
	Symbol string `json:"symbol"`
	TimeInForce *HyperliquidTimeInForce `json:"timeInForce,omitempty"`
	TriggerPrice *string `json:"triggerPrice,omitempty"`
}
