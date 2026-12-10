package types

type HyperliquidOrderStatus string

const (
	HyperliquidOrderStatus_CREATED HyperliquidOrderStatus = "created"
	HyperliquidOrderStatus_SIGNING HyperliquidOrderStatus = "signing"
	HyperliquidOrderStatus_BROADCASTING HyperliquidOrderStatus = "broadcasting"
	HyperliquidOrderStatus_PLACED HyperliquidOrderStatus = "placed"
	HyperliquidOrderStatus_FILLED HyperliquidOrderStatus = "filled"
	HyperliquidOrderStatus_PARTIALLY_FILLED HyperliquidOrderStatus = "partially-filled"
	HyperliquidOrderStatus_NOT_FILLED HyperliquidOrderStatus = "not-filled"
	HyperliquidOrderStatus_CANCELLING HyperliquidOrderStatus = "cancelling"
	HyperliquidOrderStatus_CANCELLED HyperliquidOrderStatus = "cancelled"
	HyperliquidOrderStatus_FAILED HyperliquidOrderStatus = "failed"
)
