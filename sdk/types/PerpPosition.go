package types

type PerpPosition struct {
	EntryPrice *string `json:"entryPrice,omitempty"`
	IsCross *bool `json:"isCross,omitempty"`
	Leverage *string `json:"leverage,omitempty"`
	LiquidationPrice *string `json:"liquidationPrice,omitempty"`
	MarginUsed *string `json:"marginUsed,omitempty"`
	PositionValue *string `json:"positionValue,omitempty"`
	Size *string `json:"size,omitempty"`
	Symbol *string `json:"symbol,omitempty"`
	UnrealizedPnl *string `json:"unrealizedPnl,omitempty"`
}
