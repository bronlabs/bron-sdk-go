package types

type HyperliquidOrderType string

const (
	HyperliquidOrderType_MARKET HyperliquidOrderType = "market"
	HyperliquidOrderType_LIMIT HyperliquidOrderType = "limit"
	HyperliquidOrderType_STOP_MARKET HyperliquidOrderType = "stop-market"
	HyperliquidOrderType_STOP_LIMIT HyperliquidOrderType = "stop-limit"
	HyperliquidOrderType_TAKE_PROFIT_MARKET HyperliquidOrderType = "take-profit-market"
	HyperliquidOrderType_TAKE_PROFIT_LIMIT HyperliquidOrderType = "take-profit-limit"
)
