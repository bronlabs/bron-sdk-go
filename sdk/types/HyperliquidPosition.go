package types

type HyperliquidPosition struct {
	AccountID *string `json:"accountId,omitempty"`
	CloseReason *HyperliquidPositionCloseReason `json:"closeReason,omitempty"`
	ClosedAt *string `json:"closedAt,omitempty"`
	CreatedAt *string `json:"createdAt,omitempty"`
	EntryPrice *string `json:"entryPrice,omitempty"`
	ExitPrice *string `json:"exitPrice,omitempty"`
	Fees *string `json:"fees,omitempty"`
	Funding *string `json:"funding,omitempty"`
	ID *string `json:"id,omitempty"`
	IsCross *bool `json:"isCross,omitempty"`
	IsLong *bool `json:"isLong,omitempty"`
	Leverage *string `json:"leverage,omitempty"`
	MaxSize *string `json:"maxSize,omitempty"`
	OpenedAt *string `json:"openedAt,omitempty"`
	RealizedPnl *string `json:"realizedPnl,omitempty"`
	Size *string `json:"size,omitempty"`
	Status *HyperliquidPositionStatus `json:"status,omitempty"`
	Symbol *string `json:"symbol,omitempty"`
	UpdatedAt *string `json:"updatedAt,omitempty"`
	WorkspaceID *string `json:"workspaceId,omitempty"`
}
