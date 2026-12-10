package types

type HyperliquidTradingStatus struct {
	AbstractionMode *HyperliquidAbstractionMode `json:"abstractionMode,omitempty"`
	IsTradingEnabled *bool `json:"isTradingEnabled,omitempty"`
	PortfolioMarginEligible *bool `json:"portfolioMarginEligible,omitempty"`
	PortfolioMarginIneligibleReason *string `json:"portfolioMarginIneligibleReason,omitempty"`
}
