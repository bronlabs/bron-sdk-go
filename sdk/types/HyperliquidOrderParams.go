package types

type HyperliquidOrderParams struct {
	Cloid *string `json:"cloid,omitempty"`
	IsBuy *bool `json:"isBuy,omitempty"`
	IsReduceOnly *bool `json:"isReduceOnly,omitempty"`
	LimitPrice *string `json:"limitPrice,omitempty"`
	ModifyOrderID *string `json:"modifyOrderId,omitempty"`
	OrderType *HyperliquidOrderType `json:"orderType,omitempty"`
	Orders *[]HyperliquidOrderItemParams `json:"orders,omitempty"`
	Size *string `json:"size,omitempty"`
	SlippageTolerance *string `json:"slippageTolerance,omitempty"`
	StopLoss *HyperliquidTriggerParams `json:"stopLoss,omitempty"`
	Symbol *string `json:"symbol,omitempty"`
	TakeProfit *HyperliquidTriggerParams `json:"takeProfit,omitempty"`
	TimeInForce *HyperliquidTimeInForce `json:"timeInForce,omitempty"`
	TriggerPrice *string `json:"triggerPrice,omitempty"`
}
