package types

type HyperliquidAbstractionMode string

const (
	HyperliquidAbstractionMode_UNIFIED_ACCOUNT HyperliquidAbstractionMode = "unified-account"
	HyperliquidAbstractionMode_PORTFOLIO_MARGIN HyperliquidAbstractionMode = "portfolio-margin"
	HyperliquidAbstractionMode_DEX_ABSTRACTION HyperliquidAbstractionMode = "dex-abstraction"
	HyperliquidAbstractionMode_DISABLED HyperliquidAbstractionMode = "disabled"
	HyperliquidAbstractionMode_DEFAULT HyperliquidAbstractionMode = "default"
)
