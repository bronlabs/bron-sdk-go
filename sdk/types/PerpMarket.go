package types

type PerpMarket struct {
	IsDelisted *bool `json:"isDelisted,omitempty"`
	IsListed *bool `json:"isListed,omitempty"`
	MaxLeverage *string `json:"maxLeverage,omitempty"`
	MidPrice *string `json:"midPrice,omitempty"`
	OnlyIsolated *bool `json:"onlyIsolated,omitempty"`
	Symbol *string `json:"symbol,omitempty"`
	SymbolID *string `json:"symbolId,omitempty"`
	SzDecimals *string `json:"szDecimals,omitempty"`
}
