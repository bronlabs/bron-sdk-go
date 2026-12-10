package api

import (
	"fmt"

	"context"
	"github.com/bronlabs/bron-sdk-go/sdk/http"
	"github.com/bronlabs/bron-sdk-go/sdk/types"
)

type HyperliquidAPI struct {
	http        *http.Client
	workspaceID string
}

func NewHyperliquidAPI(http *http.Client, workspaceID string) *HyperliquidAPI {
	return &HyperliquidAPI{
		http:        http,
		workspaceID: workspaceID,
	}
}

func (api *HyperliquidAPI) GetHyperliquidFills(ctx context.Context, query ...*types.HyperliquidFillsQuery) (*types.HyperliquidFills, error) {
	path := fmt.Sprintf("/workspaces/%s/hyperliquid/fills", api.workspaceID)
	var result types.HyperliquidFills
	var queryParam *types.HyperliquidFillsQuery
	if len(query) > 0 && query[0] != nil {
		queryParam = query[0]
	}
	options := http.RequestOptions{
		Method: "GET",
		Path:   path,
		Query:  queryParam,
	}
	err := api.http.RequestWithContext(ctx, &result, options)
	return &result, err
}

func (api *HyperliquidAPI) GetHyperliquidMarkets(ctx context.Context, query ...*types.HyperliquidMarketsQuery) (*types.PerpMarkets, error) {
	path := fmt.Sprintf("/workspaces/%s/hyperliquid/markets", api.workspaceID)
	var result types.PerpMarkets
	var queryParam *types.HyperliquidMarketsQuery
	if len(query) > 0 && query[0] != nil {
		queryParam = query[0]
	}
	options := http.RequestOptions{
		Method: "GET",
		Path:   path,
		Query:  queryParam,
	}
	err := api.http.RequestWithContext(ctx, &result, options)
	return &result, err
}

func (api *HyperliquidAPI) GetHyperliquidOrders(ctx context.Context, query ...*types.HyperliquidOrdersQuery) (*types.HyperliquidOrders, error) {
	path := fmt.Sprintf("/workspaces/%s/hyperliquid/orders", api.workspaceID)
	var result types.HyperliquidOrders
	var queryParam *types.HyperliquidOrdersQuery
	if len(query) > 0 && query[0] != nil {
		queryParam = query[0]
	}
	options := http.RequestOptions{
		Method: "GET",
		Path:   path,
		Query:  queryParam,
	}
	err := api.http.RequestWithContext(ctx, &result, options)
	return &result, err
}

func (api *HyperliquidAPI) GetHyperliquidPositionHistory(ctx context.Context, query ...*types.HyperliquidPositionHistoryQuery) (*types.HyperliquidPositions, error) {
	path := fmt.Sprintf("/workspaces/%s/hyperliquid/position-history", api.workspaceID)
	var result types.HyperliquidPositions
	var queryParam *types.HyperliquidPositionHistoryQuery
	if len(query) > 0 && query[0] != nil {
		queryParam = query[0]
	}
	options := http.RequestOptions{
		Method: "GET",
		Path:   path,
		Query:  queryParam,
	}
	err := api.http.RequestWithContext(ctx, &result, options)
	return &result, err
}

func (api *HyperliquidAPI) GetHyperliquidPositions(ctx context.Context, query ...*types.HyperliquidPositionsQuery) (*types.PerpPositions, error) {
	path := fmt.Sprintf("/workspaces/%s/hyperliquid/positions", api.workspaceID)
	var result types.PerpPositions
	var queryParam *types.HyperliquidPositionsQuery
	if len(query) > 0 && query[0] != nil {
		queryParam = query[0]
	}
	options := http.RequestOptions{
		Method: "GET",
		Path:   path,
		Query:  queryParam,
	}
	err := api.http.RequestWithContext(ctx, &result, options)
	return &result, err
}

func (api *HyperliquidAPI) GetHyperliquidTradingStatus(ctx context.Context, query ...*types.HyperliquidTradingStatusQuery) (*types.HyperliquidTradingStatus, error) {
	path := fmt.Sprintf("/workspaces/%s/hyperliquid/trading-status", api.workspaceID)
	var result types.HyperliquidTradingStatus
	var queryParam *types.HyperliquidTradingStatusQuery
	if len(query) > 0 && query[0] != nil {
		queryParam = query[0]
	}
	options := http.RequestOptions{
		Method: "GET",
		Path:   path,
		Query:  queryParam,
	}
	err := api.http.RequestWithContext(ctx, &result, options)
	return &result, err
}

