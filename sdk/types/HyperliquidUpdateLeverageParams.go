package types

type HyperliquidUpdateLeverageParams struct {
	IsCross bool `json:"isCross"`
	Leverage string `json:"leverage"`
	Symbol string `json:"symbol"`
}
