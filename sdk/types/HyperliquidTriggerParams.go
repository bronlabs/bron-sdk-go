package types

type HyperliquidTriggerParams struct {
	Cloid *string `json:"cloid,omitempty"`
	LimitPrice *string `json:"limitPrice,omitempty"`
	TriggerPrice string `json:"triggerPrice"`
}
