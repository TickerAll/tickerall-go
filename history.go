package tickerall

import (
	"context"
	"iter"
)

// HistoryService reads account history.
//
// The filters (symbol / from / to / limit) apply to what the broker provides for the account on connect plus
// what closed live this session: how far back that reaches is set by the broker, and they don't fetch beyond
// it. Whether a list is the whole history is on the page (Coverage).
//
// Each view comes in three forms: rows (Get, Orders, Deals, BalanceOperations), one page with its cursor
// (GetPage, OrdersPage, …), and a walk over all pages (TradePages, IterateTrades, …).
type HistoryService struct{ core *core }

// Get returns the closed-trade history for one of your broker accounts: executed deals paired into round trips, read
// from the account's own live broker connection (the equivalent of MT5's HistoryDealsGet for the recent window).
//
// Pass the id of a connected account. Returns ONE page (the newest limit rows, or the page after cursor); use
// GetPage for HasMore / NextCursor, or IterateTrades to walk every page.
func (s *HistoryService) Get(ctx context.Context, accountID string, params HistoryParams, opts ...CallOption) ([]HistoryTrade, error) {
	page, err := s.GetPage(ctx, accountID, params, opts...)
	if err != nil {
		return nil, err
	}
	return page.Trades, nil
}

// GetPage is Get with the full response: HasMore, NextCursor, and Coverage / CoverageReason when the list is not the
// account's whole history.
func (s *HistoryService) GetPage(ctx context.Context, accountID string, params HistoryParams, opts ...CallOption) (*HistoryResponse, error) {
	return call[HistoryResponse](ctx, s.core, historyRequest("history", accountID, params), opts)
}

// Orders returns the ORDER history: one row per order that reached a final state (filled, cancelled, rejected, expired),
// distinct from Get (which pairs deals into round trips).
//
// Use it to reconcile intent (orders) against fills. Each row carries the broker's own final State and the
// order's FillingType. Same filters and paging as Get.
//
// MT4 accounts: each closed trade is ONE row (state FILLED, the close on the same row) and each cancelled or
// expired pending order is a row too (state CANCELED for both): more than Get lists there (closed trades
// only). See [HistoryOrder].
func (s *HistoryService) Orders(ctx context.Context, accountID string, params HistoryParams, opts ...CallOption) ([]HistoryOrder, error) {
	page, err := s.OrdersPage(ctx, accountID, params, opts...)
	if err != nil {
		return nil, err
	}
	return page.Orders, nil
}

// OrdersPage is Orders with the full response, including HasMore and NextCursor.
func (s *HistoryService) OrdersPage(ctx context.Context, accountID string, params HistoryParams, opts ...CallOption) (*HistoryOrdersResponse, error) {
	return call[HistoryOrdersResponse](ctx, s.core, historyRequest("orders-history", accountID, params), opts)
}

// Deals returns the historical DEAL fills: one row per executed fill (the "Deals" view), distinct from Get (round
// trips) and Orders (one row per order).
//
// A position's open and close legs are SEPARATE deal rows, linked by PositionID. Each deal carries its own
// stop-loss / take-profit levels (0 = none). Real buy/sell fills only: balance/credit ledger entries live on
// BalanceOperations instead. Same filters and paging as Get.
func (s *HistoryService) Deals(ctx context.Context, accountID string, params HistoryParams, opts ...CallOption) ([]HistoryDeal, error) {
	page, err := s.DealsPage(ctx, accountID, params, opts...)
	if err != nil {
		return nil, err
	}
	return page.Deals, nil
}

// DealsPage is Deals with the full response, including HasMore and NextCursor.
func (s *HistoryService) DealsPage(ctx context.Context, accountID string, params HistoryParams, opts ...CallOption) (*HistoryDealsResponse, error) {
	return call[HistoryDealsResponse](ctx, s.core, historyRequest("deals-history", accountID, params), opts)
}

// BalanceOperations returns the balance operations: money moving in or out of the account (deposits, withdrawals,
// credits, charges, corrections, bonuses), kept SEPARATE from trades so a deposit is never summed as P/L. The
// equivalent of MT5's DEAL_TYPE_BALANCE family.
//
// Newest first like every history call (a Limit of 1 is the most recent operation): walk it backwards to fold
// into an equity curve. Bounded by what the broker provides on connect, like Get: an empty list means "none
// provided", not "never funded".
//
// For realtime, the stream's account channel pushes an update on every balance change (including
// deposits/withdrawals): call this on that push to learn what moved the balance.
func (s *HistoryService) BalanceOperations(ctx context.Context, accountID string, params BalanceOperationsParams, opts ...CallOption) ([]BalanceOperation, error) {
	page, err := s.BalanceOperationsPage(ctx, accountID, params, opts...)
	if err != nil {
		return nil, err
	}
	return page.Operations, nil
}

// BalanceOperationsPage is BalanceOperations with the full response, including HasMore and NextCursor.
func (s *HistoryService) BalanceOperationsPage(ctx context.Context, accountID string, params BalanceOperationsParams, opts ...CallOption) (*BalanceOperationsResponse, error) {
	return call[BalanceOperationsResponse](ctx, s.core, historyRequest("balance-operations", accountID, HistoryParams{From: params.From, To: params.To, Limit: params.Limit, Cursor: params.Cursor, WaitMs: params.WaitMs}), opts)
}

func historyRequest(view, accountID string, params HistoryParams) *request {
	req := get("/v1/accounts/{}/"+view, accountID).directly(accountID)
	req.addText("symbol", params.Symbol).addTime("from", params.From).addTime("to", params.To)
	req.addInt("limit", params.Limit)
	if params.Cursor != nil {
		req.add("cursor", *params.Cursor)
	}
	return req.addInt("waitMs", params.WaitMs)
}

// TradePages walks the closed trades PAGE BY PAGE, newest first, following NextCursor until HasMore is false.
//
// Each item is the full response of one page, so Coverage / CoverageReason are readable while you walk. Limit is the
// page size, and a timeout is that of one page. A failed page ends the walk with its error. Nothing is fetched until
// you range over it:
//
//	for page, err := range client.History.TradePages(ctx, accountID, tickerall.HistoryParams{}) {
//		if err != nil {
//			return err
//		}
//		fmt.Println(len(page.Trades))
//	}
func (s *HistoryService) TradePages(ctx context.Context, accountID string, params HistoryParams, opts ...CallOption) iter.Seq2[*HistoryResponse, error] {
	return pages(params.Cursor, func(cursor *string) (*HistoryResponse, error) {
		params := params
		params.Cursor = cursor
		return s.GetPage(ctx, accountID, params, opts...)
	}, func(page *HistoryResponse) HistoryPageInfo { return page.HistoryPageInfo })
}

// OrderPages walks the order history page by page: see [HistoryService.TradePages].
func (s *HistoryService) OrderPages(ctx context.Context, accountID string, params HistoryParams, opts ...CallOption) iter.Seq2[*HistoryOrdersResponse, error] {
	return pages(params.Cursor, func(cursor *string) (*HistoryOrdersResponse, error) {
		params := params
		params.Cursor = cursor
		return s.OrdersPage(ctx, accountID, params, opts...)
	}, func(page *HistoryOrdersResponse) HistoryPageInfo { return page.HistoryPageInfo })
}

// DealPages walks the deals page by page: see [HistoryService.TradePages].
func (s *HistoryService) DealPages(ctx context.Context, accountID string, params HistoryParams, opts ...CallOption) iter.Seq2[*HistoryDealsResponse, error] {
	return pages(params.Cursor, func(cursor *string) (*HistoryDealsResponse, error) {
		params := params
		params.Cursor = cursor
		return s.DealsPage(ctx, accountID, params, opts...)
	}, func(page *HistoryDealsResponse) HistoryPageInfo { return page.HistoryPageInfo })
}

// BalanceOperationPages walks the balance operations page by page: see [HistoryService.TradePages].
func (s *HistoryService) BalanceOperationPages(ctx context.Context, accountID string, params BalanceOperationsParams, opts ...CallOption) iter.Seq2[*BalanceOperationsResponse, error] {
	return pages(params.Cursor, func(cursor *string) (*BalanceOperationsResponse, error) {
		params := params
		params.Cursor = cursor
		return s.BalanceOperationsPage(ctx, accountID, params, opts...)
	}, func(page *BalanceOperationsResponse) HistoryPageInfo { return page.HistoryPageInfo })
}

// IterateTrades walks every closed trade, newest first, across all pages.
//
// Limit is the page size. Rows only: to see whether the list is the whole history (Coverage), use
// [HistoryService.TradePages] or [HistoryService.GetPage]. A failed page ends the walk with its error:
//
//	for trade, err := range client.History.IterateTrades(ctx, accountID, tickerall.HistoryParams{}) {
//		if err != nil {
//			return err
//		}
//		fmt.Println(trade.Ticket)
//	}
func (s *HistoryService) IterateTrades(ctx context.Context, accountID string, params HistoryParams, opts ...CallOption) iter.Seq2[HistoryTrade, error] {
	return rows(s.TradePages(ctx, accountID, params, opts...), func(page *HistoryResponse) []HistoryTrade { return page.Trades })
}

// IterateOrders walks every order that reached a final state: see [HistoryService.IterateTrades].
func (s *HistoryService) IterateOrders(ctx context.Context, accountID string, params HistoryParams, opts ...CallOption) iter.Seq2[HistoryOrder, error] {
	return rows(s.OrderPages(ctx, accountID, params, opts...), func(page *HistoryOrdersResponse) []HistoryOrder { return page.Orders })
}

// IterateDeals walks every deal: see [HistoryService.IterateTrades].
func (s *HistoryService) IterateDeals(ctx context.Context, accountID string, params HistoryParams, opts ...CallOption) iter.Seq2[HistoryDeal, error] {
	return rows(s.DealPages(ctx, accountID, params, opts...), func(page *HistoryDealsResponse) []HistoryDeal { return page.Deals })
}

// IterateBalanceOperations walks every balance operation: see [HistoryService.IterateTrades].
func (s *HistoryService) IterateBalanceOperations(ctx context.Context, accountID string, params BalanceOperationsParams, opts ...CallOption) iter.Seq2[BalanceOperation, error] {
	return rows(s.BalanceOperationPages(ctx, accountID, params, opts...), func(page *BalanceOperationsResponse) []BalanceOperation { return page.Operations })
}

func pages[P any](start *string, fetch func(cursor *string) (*P, error), info func(*P) HistoryPageInfo) iter.Seq2[*P, error] {
	return func(yield func(*P, error) bool) {
		for cursor := start; ; {
			page, err := fetch(cursor)
			if !yield(page, err) || err != nil {
				return
			}
			cursor = info(page).NextCursor
			if !info(page).HasMore || cursor == nil || *cursor == "" {
				return
			}
		}
	}
}

func rows[P, R any](pages iter.Seq2[*P, error], list func(*P) []R) iter.Seq2[R, error] {
	return func(yield func(R, error) bool) {
		for page, err := range pages {
			if err != nil {
				var none R
				yield(none, err)
				return
			}
			for _, row := range list(page) {
				if !yield(row, nil) {
					return
				}
			}
		}
	}
}
