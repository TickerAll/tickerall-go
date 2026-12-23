# tickerall-go

Official Go client for the [TickerAll](https://tickerall.com) REST + WebSocket API.

Place trades, stream live market data, and manage broker sessions programmatically, without an MT4/MT5 terminal in the path.

The full reference is on [pkg.go.dev](https://pkg.go.dev/github.com/TickerAll/tickerall-go).

## Install

```sh
go get github.com/TickerAll/tickerall-go
```

Requires Go 1.26 or later. The only dependency is [`github.com/coder/websocket`](https://github.com/coder/websocket); there is no cgo.

## Quickstart

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	tickerall "github.com/TickerAll/tickerall-go"
)

func main() {
	client, err := tickerall.New(os.Getenv("TICKERALL_API_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()

	session, err := client.Sessions.Start(ctx, tickerall.SessionStartParams{
		Broker:   "mt5",
		Server:   "Exness-MT5Trial7",
		Account:  tickerall.AccountNumber(12345678),
		Password: tickerall.NewSecret(os.Getenv("MT5_PASSWORD")),
	})
	if err != nil {
		log.Fatal(err)
	}

	order, err := client.Orders.Place(ctx, session.AccountID, tickerall.PlaceOrderParams{
		Type: "market", Symbol: "EURUSDm", Side: "BUY", Volume: 0.1,
		StopLoss: new(1.08), TakeProfit: new(1.10),
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("ticket", order.Ticket)

	if err := client.Sessions.End(ctx, session.AccountID); err != nil {
		log.Fatal(err)
	}
}
```

Every call follows the same pattern:

- A context first, then what the call needs, then options of the call itself: `client.Accounts.List(ctx, tickerall.WithTimeout(5*time.Second))`.
- An optional field of a request is a pointer: set it with Go's `new(1.08)`, leave it out otherwise. A field that can also be cleared is a `Patch`: `tickerall.Set("desk 7")` or `tickerall.Null[string]()`.
- A field of an answer that can be missing is a pointer too: `nil` means "not known", never `0`.
- Text with a known set of values has a named type with constants (`tickerall.OrderSideBuy`), and plain text works in its place (`"BUY"`). A value newer than your SDK version arrives as it is.
- Name the fields when you write a struct (`tickerall.ClosePositionParams{Volume: new(0.05)}`): later versions add some.

## Configuration

```go
client, err := tickerall.New(
	"cf_api_...", // required, unless you authenticate with WithHeaders
	tickerall.WithBaseURL("https://api.tickerall.com"),           // optional; this is the default
	tickerall.WithStreamURL("wss://api.tickerall.com/v1/stream"), // optional; follows the base URL
	tickerall.WithTimeout(30*time.Second),                        // default of every attempt, the body included
	tickerall.WithUserAgent("my-algo/1.0"),                       // put in front of the SDK's own
)
```

Make one `Client` and share it: it is safe for concurrent use, and it holds the connections, the replay queue and the kept sessions. Separate clients are independent, which is useful for multi-tenant code. A client that you no longer need is closed with `client.Close()`; it ends the calls that are still running, its streams and its connections.

**Direct routing** is on by default: after you connect an account, its calls and its stream go straight to the endpoint that serves it, for lower latency. It falls back to the base URL by itself whenever that is not possible, also when the endpoint stops answering; `tickerall.WithMesh(false)` turns it off.

### Your own `http.Client`

`tickerall.WithHTTPClient` brings your own `*http.Client`, for a proxy or a private root certificate. The SDK works on a copy and never changes yours. Without it the SDK uses connections of its own, which honour the proxy environment variables; the stream is opened the same way.

`net/http` repeats some requests by itself when a connection dies, which could place an order twice. The SDK prevents that for every `POST`, `PATCH` and `DELETE`, also with a client of yours whose `Transport` is an `*http.Transport`, on HTTP/1.1 and HTTP/2. It cannot be promised for a `RoundTripper` that sends a request again on its own: do not put retries there.

The API may answer a read with a redirect to the server that holds the account, so the SDK follows redirects for `GET`, at most 20 and within the call's timeout. Another server gets neither your API key nor your own headers. A `POST`, `PATCH` or `DELETE` never follows one: it fails with `HTTP_307` (or the status it was). The `CheckRedirect` of your client is not used.

## Find a broker server

Not sure of the exact server name? Search the MT5 broker directory by the **start of the broker's name** (3–64 characters; server names are not searched):

```go
found, err := client.SearchBrokers(ctx, "Exness")
if err != nil {
	return err
}
if found.Discovery == tickerall.BrokerDiscoveryFailed {
	return nil // The directory could not be reached just now (not "nothing found"); retry later.
}
for _, broker := range found.Brokers {
	for _, server := range broker.Servers {
		kind := tickerall.BrokerServerType("unknown")
		if server.Type != nil {
			kind = *server.Type // demo or live
		}
		fmt.Println(broker.Company, server.Name, kind)
	}
}
```

`Type` is read from the server name only (`nil` when the name does not say). Answers are cached for up to 6 hours (an empty answer for 1 hour), and a failed discovery is worth a retry a few minutes later; the search allows 10 requests a minute and 200 a day per customer. The query is case-insensitive.

## Sessions

```go
session, err := client.Sessions.Start(ctx, tickerall.SessionStartParams{
	Broker:   "mt5",
	Server:   "Exness-MT5Trial7",
	Account:  tickerall.AccountNumber(12345678), // or tickerall.AccountText("12345678")
	Password: tickerall.NewSecret(password),
})
if err != nil {
	return err
}
fmt.Println(session.AccountID, "demo:", session.IsDemo, "until", session.ExpiresAt)

if err := client.Sessions.End(ctx, session.AccountID); err != nil {
	return err
}
```

Credentials are sent on each `Sessions.Start`. You may leave the password out only for an account that has a remembered password; the remembered one is then used, and if the broker refuses it the call fails with 401 `BROKER_AUTH_FAILED` and `CredentialRejected()` is `true`. `Accounts.Reconnect` works the same way.

The answer to `Accounts.Reconnect` and `Sessions.Reconnect` does not say whether it is a demo account. `IsDemoKnown` is then `false`, and `IsDemo` means nothing: read it from `Accounts.Get`.

A password you do send is always checked, also when the account is already connected: the one it is connected with returns at once; a different one is tested with the broker first.

- **Refused:** the call fails with 401 `BROKER_AUTH_FAILED` and nothing changes. The account stays connected as it was and its stored password is untouched.
- **Accepted, same kind** as the current password (both master or both investor, e.g. after a change at the broker): the account switches to it and it becomes the stored password.
- **Accepted, the other kind,** or a kind that cannot be told: `Sessions.Start` returns connected and changes nothing; `Accounts.Reconnect` with that password is what switches the account to it.

Two more answers exist, and neither changes the stored password: 409 `PASSWORD_CHANGE_REQUIRES_RECONNECT` from `Accounts.Reconnect` (call `Sessions.End`, then `Sessions.Start` with the new password) and 503 `PASSWORD_CHECK_UNAVAILABLE` (retry after `RetryAfterSeconds`). By default TickerAll holds the broker password in memory only while the connection is live. The one exception is the opt-in remembered-credentials setting (Pro and Enterprise), which stores it encrypted to restore the connection after a restart.

`Sessions.Start` can refuse a login that is already linked. Both are `tickerall.ErrBroker` with status 409, and nothing is connected:

| `Code` | Meaning | What to do |
| --- | --- | --- |
| `BROKER_ACCOUNT_HELD_BY_ANOTHER_KEY` | You already have this broker account connected, under an API key this key cannot see (another key's isolated account, or a shared account when this key is isolated). | Connect with the key that owns it, or move it first with `client.Accounts.MigrateKey(ctx, accountID, &ownerAPIKeyID)`. |
| `BROKER_ACCOUNT_ALREADY_LINKED` | Another TickerAll customer has this broker account linked. | Nothing to retry. It stays linked to them until they remove it. |

### Session tokens

With `IssueToken` (Pro and Enterprise) a connect that sent the password also returns a token. Later connects send the token instead of the password:

```go
session, err := client.Sessions.Start(ctx, tickerall.SessionStartParams{
	Broker: "mt5", Server: "Exness-MT5Trial7", Account: tickerall.AccountNumber(12345678),
	Password: tickerall.NewSecret(password), IssueToken: new(true),
})
if err != nil {
	return err
}
token := session.SessionToken
if token.IsZero() {
	return nil // SessionTokenError says why
}
// Store token.Expose() like a password. Printing the token itself shows no secret.
if _, err := client.Sessions.Start(ctx, tickerall.TokenSessionStartParams{SessionToken: token}); err != nil {
	return err
}
if _, err := client.Sessions.RevokeToken(ctx, tickerall.RevokeTarget{SessionToken: token}); err != nil {
	return err
}
```

### Terminal type (MOBILE / WEB / CLIENT)

`TerminalType` picks which client the connection uses: `MOBILE` (the default), `WEB`, or `CLIENT` (a desktop terminal). All expose the full surface (account, quotes, positions, history). The type sets the broker-assigned order origin (`ENUM_DEAL_REASON`): `MOBILE` → `DEAL_REASON_MOBILE`, `WEB` → `DEAL_REASON_WEB`, `CLIENT` → `DEAL_REASON_CLIENT`, which is useful where a venue distinguishes desktop-placed orders.

`WEB` **requires the broker's web-terminal URL**: web terminals are per-broker-domain, so the API refuses the connect without it. `MOBILE` and `CLIENT` take neither web field.

```go
login := tickerall.SessionStartParams{
	Broker: "mt5", Server: "Exness-MT5Trial7", Account: tickerall.AccountNumber(12345678),
	Password: tickerall.NewSecret(password),
}

desktop := login
desktop.TerminalType = new(tickerall.TerminalTypeClient)

web := login
web.TerminalType = new(tickerall.TerminalTypeWeb)
web.WebTerminalURL = new("https://mt5.yourbroker.com")
// web.WebEndpoint = new("wss://host/path") is an optional override, rarely needed.
```

## Accounts

```go
accounts, err := client.Accounts.List(ctx)
if err != nil {
	return err
}
symbols, err := client.Accounts.Symbols(ctx, accountID)
if err != nil {
	return err
}
// Volume min/max/step + base/quote/margin currency.
specs, err := client.Accounts.SymbolSpecs(ctx, accountID)
if err != nil {
	return err
}
fmt.Println(len(accounts), "accounts", len(symbols), "symbols", len(specs), "specs")

account, err := client.Accounts.Get(ctx, accountID)
if err != nil {
	return err
}
if account.Online != nil {
	fmt.Println(len(account.Online.Positions), "open positions")
} else {
	fmt.Println("offline:", account.Offline.Hint)
}

// Remove an account from your roster: disconnects it and drops it from your list and billing;
// the broker account and open positions are untouched. The SDK forgets its login, a kept one too.
// Reversible: connect the same login again.
if _, err := client.Accounts.Remove(ctx, accountID); err != nil {
	return err
}
```

If the account is offline, call `Sessions.Start` again with credentials to reconnect.

**`CredentialRejectedAt`.** Every account from `Accounts.List` and `Accounts.Get` carries it. `nil` means nothing is wrong. A timestamp (ISO-8601 UTC) means the broker refused the account's remembered password at that time, for example because it was changed at the broker, and TickerAll stopped reconnecting it. The account is then offline and its data calls fail with `BROKER_ACCOUNT_NOT_HOT` and `CredentialRejected()` is `true`. Call `Sessions.Start` once with the current password: the account reconnects and the field is `nil` again on the next read.

```go
accounts, err := client.Accounts.List(ctx)
if err != nil {
	return err
}
for _, account := range accounts {
	if account.CredentialRejectedAt != nil {
		fmt.Println(account.ID, "needs its current password since", *account.CredentialRejectedAt)
	}
}
```

`ReadOnly` (the login cannot trade: an investor password) and `MarginMode` (`netting`, `hedging` or `exchange`) are `nil` until they are known, as on an account that is not connected. `LastHotAt` is when the account last became connected. `ServerTimeOffsetSeconds` is the broker's server offset from UTC in seconds on MT4 and MT5 accounts; `nil` until it is known, `0` for a UTC server.

**Read-only keys.** A read-only or investor-only key cannot trade, but it may call `Accounts.Remove`, `Sessions.End` and the always-hot setting (`PATCH /v1/accounts/:id/always-hot`) for any account it can see: a shared key for the shared accounts, an isolated key for the accounts it owns.

## Candles (historical OHLC)

```go
year, err := client.Candles.Get(ctx, accountID, tickerall.CandlesParams{
	Symbol: "BTCUSDm", Hours: new(8760.0), Timeframe: new(tickerall.TimeframeD1),
})
if err != nil {
	return err
}
for _, bar := range year {
	// Timestamp is the bar OPEN time in Unix seconds, in UTC; Bid mirrors Close.
	fmt.Println(bar.Timestamp, bar.Open, bar.High, bar.Low, bar.Close)
}

// The newest 200 bars.
latest, err := client.Candles.Get(ctx, accountID, tickerall.CandlesParams{
	Symbol: "EURUSD", Count: new(int64(200)), Timeframe: new(tickerall.TimeframeH1),
})
if err != nil {
	return err
}

// An exact window: set both From and To.
day, err := client.Candles.Get(ctx, accountID, tickerall.CandlesParams{
	Symbol: "EURUSD", Timeframe: new(tickerall.TimeframeM5),
	From: tickerall.TimeText("2026-11-09"), To: tickerall.TimeText("2026-11-10"),
})
if err != nil {
	return err
}
fmt.Println(len(latest), len(day))
```

`From` / `To` take `tickerall.TimeText` (ISO-8601; a bare date is 00:00:00 UTC), `tickerall.UnixTime` (seconds, or milliseconds: a number below 1e12 is read as seconds) or `tickerall.Time(t)` for a `time.Time`, which is sent as ISO-8601. An empty list means there are no bars in that range, for example because the market was closed.

Candle timestamps are UTC. The broker stamps bars on its own server clock and the API has already converted them, using the account's current offset, so do not subtract `ServerTimeOffsetSeconds` yourself. Bars from before the broker's last daylight-saving change are therefore one hour off. The one exception is an MT4 account whose offset is not known yet (`ServerTimeOffsetSeconds` is `nil`): the raw API response is then marked `timeBasis: "broker"` and the timestamps are on the broker's server clock.

Timeframes: `M1 M5 M15 M30 H1 H4 D1 W1 MN1` (defaults to `M5`). Coarser timeframes reach further back; one request returns as much history as fits in a few seconds, so pass a large `Hours` and take what comes back.

## Trade history + balance operations

```go
// Closed round-trips (profit, swap, commission per row): what the broker provides.
trades, err := client.History.Get(ctx, accountID, tickerall.HistoryParams{
	Symbol: new("BTCUSDm"), Limit: new(int64(100)),
})
if err != nil {
	return err
}

// Every order that reached a final state: filled, cancelled, rejected, expired.
orders, err := client.History.Orders(ctx, accountID, tickerall.HistoryParams{})
if err != nil {
	return err
}

// Deposits, withdrawals, credits…, kept separate from trades.
operations, err := client.History.BalanceOperations(ctx, accountID, tickerall.BalanceOperationsParams{})
if err != nil {
	return err
}
fmt.Println(len(trades), len(orders), len(operations))

// Individual fills, each with the stop-loss / take-profit on that deal: every one there is, page after page.
for deal, err := range client.History.IterateDeals(ctx, accountID, tickerall.HistoryParams{}) {
	if err != nil {
		return err
	}
	fmt.Println(deal.Ticket, deal.Entry, deal.Price)
}
```

Every history call is newest-first. `IterateTrades`, `IterateOrders`, `IterateDeals` and `IterateBalanceOperations` yield rows; `TradePages`, `OrderPages`, `DealPages` and `BalanceOperationPages` yield whole pages. They ask for a page only when it is needed, and end after the first error.

A balance operation carries `Time` (UTC) and `BrokerTime` (the same instant in the broker's server-local zone), so a shifted broker clock is visible. `Comment` is the broker's own text; `Profit` is the amount as the broker booked it and is always equal to `Amount`; `Symbol` / `PositionID` are filled only when the broker's entry carries them (brokers generally do not), `nil` otherwise. The stream's account channel sends an event on every balance change (trade settlement, deposit, withdrawal): call `BalanceOperations` on it to learn what moved the balance.

- **Orders.** `State` is `FILLED`, `CANCELED`, `REJECTED`, `EXPIRED` or `PARTIAL`, the broker's own verdict: a rejected order is never reported as cancelled. `PARTIAL` is an order that filled in part and whose record still says so; it always has a `DealCount` above 0. `FillingType` is `FOK`, `IOC`, `RETURN` or `BOC`; it is set on cancelled, rejected and expired orders and `nil` on orders that have fills. An order that never filled has the `PositionID` `"0"` and a `DealCount` of 0.
- **Is the list the whole history?** Every history page can carry `Coverage` (`partial`) with a `CoverageReason`; both are `nil` when the list is the account's whole history. `history_still_loading` means the history had not finished loading (read again shortly: it is then whole or `history_load_failed`), `history_load_failed` means it could not be loaded, or the broker did not answer the request for it (reconnect the account), and `broker_session_window` marks a history loaded for a recent window only: an MT4 account limited to a window, or an MT5 account connected with `TerminalTypeClient` (the list covers that window). Read it from a page (`GetPage`, `OrdersPage`, `DealsPage`, `BalanceOperationsPage`), or page by page with `TradePages` and its siblings; the plain list methods and the `Iterate…` ones return rows only.
- **Deals.** `StopLoss` / `TakeProfit` are always numbers: the levels on that deal, `0` when no level was set. On an `IN` deal they are the levels the position was opened with; on an `OUT` deal, the levels it had when that deal closed it. `Profit` / `Swap` / `Commission` are on closing (`OUT`) deals only. They are `nil` on an `IN` deal: treat that as "not booked", never as `0`.
- **Closed trades** (`History.Get`). `StopLoss` / `TakeProfit` are the levels the position had when it closed; `0` means no level.

**MT4 accounts.**

- `History.Get` returns the account's closed trades and `BalanceOperations` its deposits, withdrawals and credit, for the whole account, on the first read after the account connects; an account with none returns an empty list. `Coverage` is set only when the history could not be read in or was loaded for a recent window only.
- While `ServerTimeOffsetSeconds` is `nil` (the first few seconds after connect on some brokers, or a connection made while the market is closed), the UTC time fields of history rows (`OpenTime`, `CloseTime`, `Time`, `SetTime`, `ExpirationTime`) are `nil` and the `Broker…` twin (`BrokerOpenTime`, …) carries the broker's wall-clock time with no offset suffix, e.g. `"2026-11-12T18:06:12"`. Rows are ordered and `From` / `To`-filtered on that clock meanwhile, so read again once it is known (the page marks this with `TimeBasis`); the UTC fields are then filled and the twins carry their numeric offset.
- On closed trades `CloseTicket` is always `nil`, `Profit` is before swap and commission, and there are no partial rows; `TakeProfit`, `Comment` and `Magic` are `nil` only when a row does not carry them. Balance rows are deposits, withdrawals or credit, with no `DealType` and the broker's `Comment`.
- `History.Orders` lists each closed trade as one `FILLED` row (`Price` is the open price, with `ClosePrice`, `CloseTime`, `Profit`, `Swap`, `Commission` on the same row; `DealCount` is `nil`) together with the pending orders that were cancelled or expired (`CANCELED` for both, with `Type`, `SetTime`, `ExpirationTime`); `Time` is the trade's close or the order's removal. MT4 does not tell an expiry from a cancel. It is more complete than `History.Get`, which lists closed trades only. An MT4 account whose connection cannot list its cancelled orders answers 501 `MT4_ORDERS_HISTORY_UNAVAILABLE`.
- `History.Deals` is MT5-only: 501 `MT4_DEALS_HISTORY_UNAVAILABLE`.
- Closing a position returns no `DealTicket`, and a partial close also returns `RemainderTicket`: the new ticket the still-open part continues under (`nil` if not known yet, and on a full close and on MT5); `ClosePrice`, `Profit`, `Swap` and `Commission` come from the broker's record of the closed trade and are all `nil` if it has not arrived within about 2.5 seconds. Pending orders and symbol specs work on MT4 and MT5 alike.

## Orders + positions

```go
order, err := client.Orders.Place(ctx, accountID, tickerall.PlaceOrderParams{
	Type: "market", Symbol: "EURUSDm", Side: "BUY", Volume: 0.1,
})
if err != nil {
	return err
}
fmt.Println(order.Ticket, order.Status, order.Timestamp)

pending, err := client.Orders.Place(ctx, accountID, tickerall.PlaceOrderParams{
	Type: "limit", Symbol: "EURUSDm", Side: "BUY", Volume: 0.1, Price: new(1.08),
})
if err != nil {
	return err
}
if _, err := client.Orders.CancelPending(ctx, accountID, pending.Ticket); err != nil {
	return err
}

levels := tickerall.ModifyPositionParams{StopLoss: new(1.085)}
if _, err := client.Positions.Modify(ctx, accountID, order.Ticket, levels); err != nil {
	return err
}
partly := tickerall.ClosePositionParams{Volume: new(0.05)}
if _, err := client.Positions.Close(ctx, accountID, order.Ticket, partly); err != nil {
	return err
}
if _, err := client.Positions.Close(ctx, accountID, order.Ticket, tickerall.ClosePositionParams{}); err != nil {
	return err
}
```

A pending order can be accepted before the broker has named its ticket (on a `WEB` account). `Ticket` is then `0`: the order is placed, so do not place it again; find it with `Orders.ListPending`.

One-cancels-other pairs, and positions that close at a set time:

```go
pair, err := client.OCO.Place(ctx, accountID, tickerall.PlaceOCOParams{Legs: [2]tickerall.OCOLegParams{
	{Type: "stop", Symbol: "EURUSDm", Side: "BUY", Volume: 0.1, Price: 1.12},
	{Type: "stop", Symbol: "EURUSDm", Side: "SELL", Volume: 0.1, Price: 1.06},
}})
if err != nil {
	return err
}
if _, err := client.OCO.Cancel(ctx, pair.ID); err != nil {
	return err
}

// Two pending orders that exist already.
resting := tickerall.LinkOCOParams{Tickets: [2]tickerall.AnyTicket{
	tickerall.Ticket(4072808150), tickerall.Ticket(4072808151),
}}
if _, err := client.OCO.Link(ctx, accountID, resting); err != nil {
	return err
}

closing := tickerall.TimeText("2026-12-01T15:30:00Z")
if _, err := client.Positions.SetExpiration(ctx, accountID, tickerall.Ticket(4072808152), closing); err != nil {
	return err
}
```

## Bulk operations

Execute one action across many of your accounts in a single request. Bulk requires an eligible plan: a request without it returns `403 BULK_REQUIRES_PRO`; see [pricing](https://tickerall.com/pricing) for what's included. A bulk call spans N broker sessions and is **not** atomic. Partial success is the contract: every account's outcome comes back in `Results`, and a mix of success and failure is not an `error`.

> Bulk **trading** (place/close/modify/cancel) currently runs on **demo** accounts; live trading is coming soon. The bulk **read** works on all your accounts, demo or live.

```go
// Place the same order across several accounts.
placed, err := client.Bulk.Place(ctx, []tickerall.BulkOrderInput{
	{AccountID: "acc_1", Type: new(tickerall.OrderTypeMarket), Symbol: "EURUSDm", Side: "BUY", Volume: 0.1},
	{AccountID: "acc_2", Type: new(tickerall.OrderTypeMarket), Symbol: "EURUSDm", Side: "BUY", Volume: 0.2},
})
if err != nil {
	return err
}
for _, result := range placed.Results {
	fmt.Println(result.AccountID, result.Status) // filled or failed: Code, Reason and Outcome say why
}

// Close positions: explicit tickets…
_, err = client.Bulk.ClosePositions(ctx, tickerall.BulkCloseItems{{AccountID: "acc_1", Ticket: 4072808150}})
if err != nil {
	return err
}
// …or by intent, each account with its own broker-native symbol. No symbol flattens the account.
_, err = client.Bulk.ClosePositions(ctx, tickerall.BulkCloseTargets{
	{AccountID: "acc_1", Symbol: new("EURUSDm")},
	{AccountID: "acc_2"},
})
if err != nil {
	return err
}

// Modify SL/TP, cancel + modify pending orders.
_, err = client.Bulk.ModifyPositions(ctx, tickerall.BulkModifyPositionItems{
	{AccountID: "acc_1", Ticket: 4072808150, StopLoss: new(1.085)},
})
if err != nil {
	return err
}
_, err = client.Bulk.CancelPending(ctx, tickerall.BulkCancelTargets{{AccountID: "acc_1", Symbol: new("EURUSDm")}})
if err != nil {
	return err
}
_, err = client.Bulk.ModifyPending(ctx, tickerall.BulkModifyPendingItems{
	{AccountID: "acc_1", Ticket: 4072808151, Price: new(1.0805)},
})
if err != nil {
	return err
}

// Live state of many accounts at once (balance/equity/margin + open positions): these two, or your whole
// roster with an empty BulkReadOptions.
roster, err := client.Bulk.ReadAccounts(ctx, tickerall.BulkReadOptions{
	IDs:     []string{"acc_1", "acc_2"},
	Include: []tickerall.BulkInclude{tickerall.BulkIncludeAccount, tickerall.BulkIncludePositions},
})
if err != nil {
	return err
}
fmt.Println(roster.Summary.Online, "of", roster.Summary.Total, "online")
```

In close/cancel by intent, **each target carries its own broker-native symbol**, so a mixed-broker roster (one broker's `EURUSDm` + another's `EURUSD`) is handled in one call. Leave a target's symbol out to flatten every position on that account; a target whose symbol matches nothing simply reports `no matching open positions`.

Every write method generates an `Idempotency-Key` (pass your own with `WithIdempotencyKey` to control retries), exactly like the single-account methods.

## Copy Trading

Mirror one **master** account's trades to many **follower** accounts, each scaled, symbol-mapped, and risk-clamped to its own size. Create a set, tune each follower, arm it, and the moment the master trades (through TickerAll) the followers follow. All accounts are your own. Copy Trading requires an eligible plan: a request without it returns `403 COPY_REQUIRES_PRO`; see [pricing](https://tickerall.com/pricing).

> Copy **trading** currently mirrors to **demo** followers; live is coming soon. Managing sets + reading stats works on all accounts.

```go
// One master, followers each with their own sizing + risk.
set, err := client.Copy.CreateSet(ctx, tickerall.CopyCreateSetInput{
	Name:            "My desk",
	MasterAccountID: "acc_master",
	Followers: []tickerall.CopyFollowerInput{
		// Scale by equity ratio.
		{FollowerAccountID: "acc_1", SizingMethod: new(tickerall.CopySizingMethodProportional)},
		// Half the master's size.
		{FollowerAccountID: "acc_2", SizingMethod: new(tickerall.CopySizingMethodMultiplier), SizingValue: tickerall.Set(0.5)},
		{
			FollowerAccountID: "acc_3", SizingMethod: new(tickerall.CopySizingMethodFixed),
			SizingValue: tickerall.Set(0.01), SymbolBlock: []string{"XAUUSD"},
		},
	},
})
if err != nil {
	return err
}

// Start mirroring (Pause stops it).
if _, err := client.Copy.Arm(ctx, set.ID); err != nil {
	return err
}

// Manage followers. A setting left out is untouched; Null clears it.
follower, err := client.Copy.AddFollower(ctx, set.ID, tickerall.CopyFollowerInput{
	FollowerAccountID: "acc_4", Reverse: new(true), MaxSlippagePips: tickerall.Set(3.0),
})
if err != nil {
	return err
}
_, err = client.Copy.UpdateFollower(ctx, set.ID, follower.ID, tickerall.CopyFollowerConfig{
	MaxLot: tickerall.Set(1.0), MinMasterLot: tickerall.Null[float64](),
})
if err != nil {
	return err
}

// Totals, replication rate, per-follower rollups, and every mirrored action.
stats, err := client.Copy.GetStats(ctx, set.ID)
if err != nil {
	return err
}
page, err := client.Copy.GetLog(ctx, set.ID, tickerall.CopyLogOptions{Limit: new(int64(50))})
if err != nil {
	return err
}
fmt.Println(stats.Totals.OK, "copied,", len(page.Entries), "log rows")
```

**Sizing** per follower: `proportional` (by equity ratio: a small account gets proportionally small trades), `multiplier` (× a factor), `fixed` (constant lots), or `risk_percent`. **Per-follower controls** include lot clamps, exposure caps, symbol allow/block lists, a daily-loss stop, inverse copy (`Reverse`), a slippage guard, a min-master-lot filter, and per-broker `SymbolOverrides`. A follower's symbol auto-resolves from the master's (suffix-normalized); set `SymbolOverrides` for anything cross-broker that doesn't.

## Rate limits

Every response carries `RateLimit-Limit`, `RateLimit-Remaining` and `RateLimit-Reset` headers for the request class it fell into (a `429` adds `Retry-After`). To plan ahead across every class, read your current budget:

```go
limits, err := client.GetRateLimits(ctx)
if err != nil {
	return err
}
for _, class := range limits.Classes {
	fmt.Printf("%s: %d/%d left, resets in %ds\n", class.Class, class.Remaining, class.Limit, class.ResetSeconds)
}
```

Requests are metered in four classes: `connect` (opening/reconnecting sessions), `order` (placing/modifying/cancelling orders), `candle` (candle fetches) and `read` (every other account, position and history read), each with its own per-minute budget on your plan's tier (`limits.Tier`, `limits.WindowSeconds`).

## Idempotency

State-changing calls (`Sessions.Start`, `Orders.Place`, `Positions.Close`, `Positions.Modify`, …) generate an `Idempotency-Key` (UUID v4) each. The API stores a successful response under the key for 24 hours: sending the same key again inside that window replays that response instead of executing a second time. Only a success is stored, and one whose answer never reached you may not be: after an error, a timeout or a lost connection the same key can execute again. Pass your own key to control retries on your side:

```go
order := tickerall.PlaceOrderParams{Type: "market", Symbol: "EURUSDm", Side: "BUY", Volume: 0.1}
_, err := client.Orders.Place(ctx, accountID, order, tickerall.WithIdempotencyKey("my-strategy-tick-12345"))
if err != nil {
	return err
}
```

A trade call can answer 503 `EDGE_UNREACHABLE` with a `Retry-After` header while the broker connection is being re-established. Nothing was sent to the broker (`Outcome` is `not_sent`), so the same request can be made again, with the same `Idempotency-Key`. With `WithQueueIfReconnecting` the SDK does that for you: every replay carries the same key. Without it the call fails once with `ErrServiceUnavailable` (`RetryAfterSeconds` says how long to wait); a retry you make yourself gets a new key unless you pass the same one on both calls.

**409 `TRADE_UNCONFIRMED`: the outcome is unknown.** The order, close, modify or cancel was sent to the broker but its answer did not arrive, so it may have executed. Do not send it again, as it can execute a second time under the same key: look for it as shown below. It is an `ErrTradeUnconfirmed` (`OutcomeUnknown()` is `true`, `Transient()` is `false`) and the SDK never retries it, with or without `WithQueueIfReconnecting`; batch results (`Positions.CloseAll`, `Orders.CancelAll`, the `Bulk` writes) can carry the code `TRADE_UNCONFIRMED` and the outcome `unknown` on an item, which means the same for that one item.

**`Outcome` on a trade error.** A failed trade request says what is known in `Outcome` (also on a failed batch item): `not_sent` means nothing was sent to the broker, so the same request can be made again; `unknown` means it may have executed, so do not send it again: it was sent and the answer did not arrive, the request was accepted but the answer cannot be read, the error answer was cut off on its way to you, or a proxy on the way answered in its place (a 5xx without an error of the API in it). It is empty when the broker itself refused the request, such as `NO_MONEY` or `MARKET_CLOSED`: nothing executed, and the code says why.

**A network error, a timeout or a bare 5xx says nothing about the trade.** After `NETWORK_ERROR` and `REQUEST_TIMEOUT`, `Transient()` is `true`, but the request may have reached the broker and only its answer got lost. A bare 5xx has no error of the API in it: `HTTP_502`, or `PARSE_ERROR` with status 502. It comes from a proxy on the way that lost the API, perhaps while the trade ran. `OutcomeUnknown()` is then `true`, except after a 502 or 503 through the base URL, which is `Transient()`. The same goes for a call whose context ended. Do **not** send the trade again: when the connection drops before the answer, the same request can execute a second time, under the same key too. Look at the positions, the pending orders and the history instead. A trade that is there was placed. One that is not there is **not known**: the order may still be on its way to the broker, an offline account shows nothing, and the history may still be loading. Look again later, and then decide.

This example never orders twice. `errors.Is(err, errNotKnown)` tells "not known" from a refusal, after which nothing was traded:

```go
// errNotKnown means that the order may have been placed. Do not order again: look again later with wasPlaced.
var errNotKnown = errors.New("not known whether the order was placed")

// placeOnce places one order per signal. nil: placed. errNotKnown: see there. Any other error: refused, not placed.
func placeOnce(ctx context.Context, client *tickerall.Client, accountID, signal string) error {
	// The comment (up to 31 characters) finds the trade again.
	order := tickerall.PlaceOrderParams{Type: "market", Symbol: "EURUSDm", Side: "BUY", Volume: 0.1, Comment: &signal}
	_, err := client.Orders.Place(ctx, accountID, order, tickerall.WithIdempotencyKey(signal))
	if err == nil || refused(err) {
		return err
	}
	placed, lookErr := wasPlaced(ctx, client, accountID, signal)
	if placed {
		return nil
	}
	return errors.Join(errNotKnown, err, lookErr)
}

// refused is true when the error says for certain that nothing was traded.
func refused(err error) bool {
	var apiErr *tickerall.APIError
	if errors.As(err, &apiErr) {
		return apiErr.Outcome == tickerall.TradeOutcomeNotSent || apiErr.Status/100 == 4 && !apiErr.OutcomeUnknown()
	}
	var argumentErr *tickerall.ArgumentError
	return errors.As(err, &argumentErr)
}

// wasPlaced looks for the trade of a signal. false does not say that there is none: the order may still be on its way, an
// offline account shows nothing, and the history may still be loading.
func wasPlaced(ctx context.Context, client *tickerall.Client, accountID, signal string) (bool, error) {
	// Only the start counts, as a broker may add to a comment ("[sl]"). So no signal may be the start of another one.
	ours := func(comment string) bool { return strings.HasPrefix(comment, signal) }
	account, err := client.Accounts.Get(ctx, accountID)
	if err != nil || account.Online == nil {
		return false, err
	}
	for _, position := range account.Online.Positions {
		if ours(position.Comment) {
			return true, nil
		}
	}
	for _, pending := range account.Online.Orders {
		if ours(pending.Comment) {
			return true, nil
		}
	}
	// It may have been closed again already, by a stop-loss for example.
	lastDay := tickerall.HistoryParams{From: tickerall.Time(time.Now().Add(-24 * time.Hour))}
	for trade, err := range client.History.IterateTrades(ctx, accountID, lastDay) {
		if err != nil {
			return false, err
		}
		if trade.Comment != nil && ours(*trade.Comment) {
			return true, nil
		}
	}
	return false, nil
}
```

The answer to a trade that was accepted can also be empty or unreadable: `PARSE_ERROR` with a 2xx `Status` and `OutcomeUnknown()` `true`. Look for the trade in the same way and do not send it again; the SDK does not either.

## Resilience

TickerAll keeps a fast, always-on connection to your broker, and the SDK is built so a momentary backend blip (a deploy, a restart, a network hiccup) **doesn't break an idle app**. The stream reconnects silently and re-sends your subscriptions; nothing fails unless you actively try to do something during the window.

**Trades fail fast by default.** If you place an order while TickerAll is momentarily unreachable, you get an `ErrServiceUnavailable` right away, so you can re-decide with fresh prices rather than fire a stale order late:

```go
placed, err := client.Orders.Place(ctx, accountID, order)
switch {
case err == nil:
	fmt.Println(placed.Ticket)
case errors.Is(err, tickerall.ErrServiceUnavailable):
	// Momentarily unreachable, and the order may have been placed all the same: look for it and
	// do not order again (see "Idempotency").
	log.Println(err)
default:
	return err // refused, or not known either: "Errors" tells them apart
}
```

**Queue-and-replay (opt-in).** For calls that aren't price-sensitive (a pending order, an SL/TP edit), `WithQueueIfReconnecting` has the SDK hold the call and replay it, with the same idempotency key, until connectivity returns or `WithQueueMax` (default 60 s) elapses:

```go
levels := tickerall.ModifyPositionParams{StopLoss: new(1.085)}
_, err := client.Positions.Modify(ctx, accountID, ticket, levels,
	tickerall.WithQueueIfReconnecting(), tickerall.WithQueueMax(30*time.Second))
if err != nil {
	return err
}
```

A queued call does not survive every lost answer. One that was sent over direct routing and then timed out, lost its connection or got a bare 5xx may have executed, and a replay could execute it again, so it fails with that `REQUEST_TIMEOUT`, `NETWORK_ERROR` or 5xx: look for the trade (see "Idempotency") and do not send it again. A direct connection that could not be made at all sent nothing, so the call goes to the base URL at once. A call that lost its answer there is replayed, except to a bare 5xx other than 502 and 503: the API knows the key of an attempt that succeeded, but not of one that was cut off while the trade was still running (a restart, or your call timed out) or that never got the broker's answer, so in rare cases a replay executes the trade again. The replays then stay on the base URL. And once any attempt lost its answer, a call that gives up fails with that error, whatever a later attempt was told.

Queued calls replay in the order they were made. A call blocks until it is done, so calls you make from several goroutines take the order in which these get to run. Ending a call's context takes it out of the queue. Avoid this for market orders: a delayed fill at a moved price is usually worse than a fast failure.

### Keep a session alive (auto re-arm)

For an account you want to stay connected with no manual reconnect, start it with `KeepAlive` instead of `Start`. The SDK caches the broker credentials **in your process's memory** (never persisted) and transparently re-supplies them, re-arming the session, if the account ever goes cold (e.g. TickerAll restarted and dropped its server-side credentials):

```go
session, err := client.Sessions.KeepAlive(ctx, tickerall.SessionStartParams{
	Broker: "mt5", Server: "Exness-MT5Trial7", Account: tickerall.AccountNumber(12345678),
	Password: tickerall.NewSecret(password),
})
if err != nil {
	return err
}

// A later call that hits a cold account re-arms it and runs again, once.
_, err = client.Orders.Place(ctx, session.AccountID, tickerall.PlaceOrderParams{
	Type: "market", Symbol: "ETHUSDm", Side: "BUY", Volume: 0.1,
})
if err != nil {
	return err
}

client.Sessions.StopKeepAlive(session.AccountID) // no more re-arms; Sessions.End drops the login too
```

- The live **stream** re-arms kept sessions automatically when it reconnects, so subscriptions resume against a hot account.
- Observe re-arms with a hook: `tickerall.WithOnRearm(func(accountID string) { log.Println("re-armed", accountID) })`. It must not block: it runs inside the call that found the account cold, or while the stream reconnects. Do not make a call with `WithQueueIfReconnecting` in it: that one waits behind a queued call that waits for the hook. A panic in it is recovered and dropped, so that a broken log line cannot break the trade that waits for it.
- Proactively recover after a known outage: `Sessions.RearmPending` re-arms every kept account that TickerAll reports cold (or inspect `Sessions.PendingRearm` yourself).
- **No re-arm after a rejected password.** When a call fails with `BROKER_ACCOUNT_NOT_HOT` and `CredentialRejected()` is `true`, the broker has refused the account's remembered password. The SDK does not reconnect and does not retry: the call returns that error at once, and the stream's automatic re-arm skips the account. Call `Sessions.KeepAlive` again with the current password (or `Sessions.Rearm` to retry the cached one yourself).
- A kept session is re-armed with the login that worked last: a password or token that `Sessions.Start`, `Accounts.Reconnect` or `Sessions.Reconnect` connected it with replaces the one before.
- Credentials the SDK caches live in your process's RAM only, one login per account (a new one replaces the old), until `Sessions.End`, `Accounts.Remove`, `Accounts.Disconnect` or `client.Close()`; closing a client also drops those of the seats made from it. `StopKeepAlive` ends the re-arms only: the login stays in memory for direct routing, which sends it to renew its short-lived token. Unless you opted in to remembered credentials, TickerAll does not store broker passwords, so after a TickerAll restart a kept session is recovered by *your* SDK re-supplying them (automatically).

## Live stream

```go
stream, err := client.Stream.Connect(ctx)
if err != nil {
	return err
}
defer stream.Close()

if err := stream.SubscribeTicks(accountID, "EURUSDm", "XAUUSDm"); err != nil {
	return err
}
if err := stream.SubscribePositions(accountID); err != nil {
	return err
}
if err := stream.SubscribeAccount(accountID); err != nil {
	return err
}

for event := range stream.Events(ctx) {
	switch event := event.(type) {
	case *tickerall.TickEvent:
		fmt.Println(event.Symbol, event.Bid, event.Ask)
	case *tickerall.PositionEvent:
		fmt.Println(event.Event, event.Position.Ticket)
	case *tickerall.AccountEvent:
		fmt.Println(event.Snapshot.Balance)
	case *tickerall.StreamErrorEvent:
		log.Println(event.Message)
	case *tickerall.StreamReconnectEvent:
		log.Println("reconnecting, attempt", event.Attempt)
	case *tickerall.StreamCloseEvent:
		log.Println("closed:", event.Code, event.Reason)
	}
}
```

The loop ends when its context ends, or once the stream is closed. The stream itself lives until `stream.Close()` or `client.Close()`: the context of `Connect` bounds the first connection only. If that one cannot be made, `Connect` returns the error and nothing goes on behind it.

Each `Events` call is an independent consumer that gets everything from then on, in order (the first one also gets what came before it, the latest 4096 events at most, so subscribing first loses nothing). A slow or blocked consumer holds up neither the stream nor the others. Nothing is dropped, so events pile up in memory, **without a limit**, for a consumer that is slower than the market.

The body of the loop runs on your goroutine, one event at a time, and a panic in it is yours, as in any loop. If you start goroutines from it, they run in any order, and an older price may be handled after a newer one: hand the events to one goroutine per account or symbol when the order matters. Consumers share the events, so do not change them.

If only the current price matters, read it instead:

```go
if tick, ok := stream.LatestTick("EURUSDm"); ok {
	return tick.Bid, nil // from memory
}
// Subscribes if needed, and waits for the first tick (5 s by default).
tick, err := stream.WaitForTick(ctx, "EURUSDm", tickerall.WaitForTickParams{AccountID: accountID})
return tick.Bid, err
```

`LatestTick` returns the last tick **seen**, however old, of any account: it stays through an outage, until you unsubscribe. `WaitForTick` returns only a tick of the current connection and, when you name an account, of that account. Before you trade on a tick, check `stream.IsConnected()`, its `Timestamp` and its `Stale` flag: `true` marks a last-known quote instead of a live tick, such as a closed market's last price, which is also what the first tick can be.

Position lifecycle only: opens, full or partial closes and SL/TP changes, never the per-second profit updates of `SubscribePositions`:

```go
// Name no kind for all three.
if err := stream.SubscribePositionEvents(accountID, tickerall.PositionLifecycleKindClose); err != nil {
	return err
}
for event := range stream.Events(ctx) {
	closed, ok := event.(*tickerall.PositionCloseEvent)
	if !ok {
		continue
	}
	fmt.Println(closed.Position.Ticket, closed.CloseType)
	if closed.Profit != nil {
		fmt.Println("profit", *closed.Profit)
	}
}
```

Nothing is sent on subscribe or replayed on reconnect: read the open positions with `Accounts.Get` first. A figure that is not known is `nil`, never `0`. MT5 closes carry the closing deal's `ClosePrice`, `Profit`, `Swap`, `Commission`, `DealTicket` and a `client`/`sl`/`tp` reason (`Reason` is one of `client`, `sl`, `tp`, `stopout`, `manager` or `nil`); an event whose deal has not arrived waits for it up to half a second, then goes out with them `nil`. MT4 closes carry price, profit, swap, commission, an `sl`/`tp` reason and, on a partial close, the remainder's `RemainderTicket`. The channel is subscribed in a message of its own (on reconnect too), so a server without it cannot take your other channels down.

Connection state is queryable any time:

```go
fmt.Println(stream.State()) // connecting, open, reconnecting or closed
if !stream.IsConnected() {
	// Returns once it is live; an error on timeout, or when the stream is closed.
	if err := stream.WaitUntilConnected(ctx, tickerall.WithTimeout(10*time.Second)); err != nil {
		return err
	}
}
```

The stream:

- Reconnects on disconnect with exponential backoff (1s, 2s, 4s, 8s, 16s, max 30s, with jitter), silently, so an idle app never breaks on a backend blip. It starts again at 1s once something was received.
- Re-sends all known subscriptions on reconnect. Those of a kept account follow as soon as its own re-arm has ended, so a slow login holds up no other account.
- Moves by itself when you subscribe to an account that its direct endpoint does not serve: a `*StreamCloseEvent` (code 1000), a `*StreamReconnectEvent` (attempt 1) and a `*StreamOpenEvent`, without a pause. As in any outage, what is sent in between is missed.
- Sends a heartbeat every 25 seconds; force-reconnects when nothing at all arrives for 10 seconds after it.
- Reports trouble as a `*StreamErrorEvent` and goes on. Do not ignore these: after `Subscribe rejected: …` nothing arrives for that subscription, though the stream is open. It is asked for again after the next reconnect, or when you subscribe again (once the account is connected, for example). `STREAM_DROPPED: …` says that an account's subscriptions have ended: subscribe to it again.
- Does not buffer ticks missed while disconnected (mirrors the server contract: discard stale state if you reconnect).

### Tick order and gap detection

Every tick is numbered once, when TickerAll receives it, so every connection streaming the same account reads the same numbers:

- `Seq`: the symbol's tick number on the account. It starts at 1 and goes up by exactly 1 with every tick of the symbol. It keeps counting while you are not connected, so the first tick you receive is usually not 1.
- `SeqEpoch`: identifies one uninterrupted run of that numbering. When it changes, a new run has started (the account's connection to the broker was re-established) and `Seq` starts again at 1. It is an identifier: compare it for equality only. A larger or smaller value says nothing about which run is newer.
- `Ts`: when our server received the tick, in milliseconds since the Unix epoch.

Inside one `SeqEpoch`, the larger `Seq` is the newer tick, and a jump of more than 1 is the number of ticks that were sent and did not reach you. Any change of `SeqEpoch` is a break in the series: quotes published in between were never received, and the first tick you receive in the new run is not always 1, so count gaps from the first one you receive. On a single connection, runs arrive one after the other; if you merge two connections, one can still be delivering the run that ended while the other is on the new one, so remember the last few `SeqEpoch` values you have moved on from and ignore ticks that still carry one.

```go
type run struct {
	epoch, seq int64
	ended      []int64
}

// track reports breaks in the numbering. runs has one entry per account and symbol.
func track(runs map[string]*run, tick *tickerall.TickEvent) {
	if tick.Seq == nil || tick.SeqEpoch == nil {
		return // not numbered, see below
	}
	seq, epoch := *tick.Seq, *tick.SeqEpoch
	key := tick.AccountID + ":" + tick.Symbol
	r := runs[key]
	if r == nil {
		r = &run{epoch: epoch, seq: seq - 1}
		runs[key] = r
	}
	if slices.Contains(r.ended, epoch) {
		return // late tick of a run you already left
	}
	if epoch != r.epoch { // any change = a new run
		r.ended = append(r.ended, r.epoch)
		if len(r.ended) > 8 {
			r.ended = r.ended[1:]
		}
		r.epoch, r.seq = epoch, seq-1 // count from the first tick you get in it
		log.Println("numbering restarted", tick.Symbol)
	}
	if seq <= r.seq {
		return // not newer than what you have (a second connection)
	}
	if seq > r.seq+1 {
		log.Println("missed", seq-r.seq-1, tick.Symbol)
	}
	r.seq = seq
}
```

The three fields are `nil` (never 0) on an account whose server does not number ticks yet, so test for presence.

## Errors

An answer of the API that is an error, and a request that got no answer, is a `*tickerall.APIError`. Tell the classes apart with `errors.Is`, and read the fields with `errors.As`:

```go
_, err := client.Orders.Place(ctx, accountID, order)
var apiErr *tickerall.APIError
switch {
case errors.As(err, &apiErr) && apiErr.Outcome == tickerall.TradeOutcomeNotSent:
	// Nothing reached the broker: the same request can be made again.
case errors.Is(err, tickerall.ErrServiceUnavailable), apiErr != nil && (apiErr.OutcomeUnknown() || apiErr.Status >= 500),
	errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded), errors.Is(err, tickerall.ErrClosed):
	// A timeout, a lost connection, an answer that does not say what happened, or a call that was stopped on its
	// way. The order may have been placed: look for it, do not order again. See "Idempotency".
case errors.Is(err, tickerall.ErrBroker):
	// The broker rejected the order, the broker is offline, etc.
case apiErr != nil && apiErr.Code == "FREE_TIER_LIVE_REJECTED":
	// Live accounts aren't enabled on this plan: upgrade to trade live.
case errors.Is(err, tickerall.ErrValidation):
	fmt.Printf("bad input: %s\n", apiErr.Details)
case apiErr != nil:
	// Any other refusal by the API.
	fmt.Println(apiErr.Status, apiErr.Code, apiErr.Message, apiErr.RequestID)
case err != nil:
	// The SDK refused an argument and sent nothing.
	return err
}
```

`Transient()` is `true` only for `ErrServiceUnavailable` (a connectivity blip) whose outcome is not known to be unknown, `false` for everything else (auth, validation, broker rejection: these won't change on retry). It does not mean that nothing happened, nor that a trade can be sent again: only an `Outcome` of `not_sent` says so. Otherwise look for the trade first (see "Idempotency").

Every `*APIError` also carries:

- `Details`: the server's structured details as raw JSON: the same values, encoded anew.
- `Reason`: the reason in the details when the server sent one, else `""`.
- `Outcome`: on a failed trade request, `not_sent` or `unknown` (see above); `""` on a broker refusal, a network error, a timeout, a bare 502 or 503 of the base URL, and errors of a read.
- `CredentialRejected()` / `CredentialRejectedAt`: `true` and the time (ISO-8601 UTC) when the broker refused the account's remembered password. Sent on 409 `BROKER_ACCOUNT_NOT_HOT` from account data calls, and on 401 `BROKER_AUTH_FAILED` from a connect that carried no password. Retrying cannot help; connect once with the current password. A 422 `BROKER_ACCOUNT_INVALID` (the broker refused the account itself) never sets it.
- `RetryAfterSeconds`: the response's `Retry-After`, or `nil`. It comes with retryable answers such as 503 `EDGE_UNREACHABLE` (the broker connection is being re-established). Reads are never retried by the SDK: wait that long and call again. A call made with `WithQueueIfReconnecting` waits at least that long between replays, unless its queue time (`WithQueueMax`) ends sooner: the last replay then goes out at that end. It is also set on a connect that fails with 401 `BROKER_AUTH_FAILED` and the reason `ACCOUNT_NOT_READY` (the broker accepted the login, the account was not ready in time, the password was not rejected): connect again after that many seconds.

```go
_, err := client.Accounts.Symbols(ctx, accountID)
if apiErr, ok := errors.AsType[*tickerall.APIError](err); ok && apiErr.CredentialRejected() {
	// The broker refused the remembered password at apiErr.CredentialRejectedAt:
	// ask for the current password, then Sessions.Start.
	fmt.Println("the broker refused the password at", apiErr.CredentialRejectedAt)
}
```

| Error | Status / code | Notes |
| --- | --- | --- |
| `ErrAuth` | 401 | invalid or missing API key |
| `ErrForbidden` | 403 | includes `FREE_TIER_LIVE_REJECTED` |
| `ErrValidation` | 400 / 422 | bad request body or params |
| `ErrNotFound` | 404 | unknown account, ticket, etc. |
| `ErrBroker` | broker-coded (e.g. `BROKER_*`) | broker rejection or broker connection issues; includes 409 `BROKER_ACCOUNT_HELD_BY_ANOTHER_KEY` and `BROKER_ACCOUNT_ALREADY_LINKED` |
| `ErrTradeUnconfirmed` | 409 `TRADE_UNCONFIRMED` | sent to the broker, outcome unknown; never retried by the SDK. Look for the trade, do not send it again |
| `ErrServiceUnavailable` | network / timeout / bare 502·503 | **transient**: TickerAll momentarily unreachable. After a network error, a timeout or a bare 502·503 a trade may have been placed: look for it, and do not send it again unless `Outcome` is `not_sent`. Not transient when `OutcomeUnknown()` is `true`. Includes 503 `EDGE_UNREACHABLE` (see `RetryAfterSeconds`) |
| none of these | any other | an `*APIError`: check `Code`. The SDK's own codes are constants: `CodeRequestTimeout`, `CodeNetworkError`, `CodeQueueTimeout`, `CodeNoKeptCredentials`, `CodeParseError` |
| `*ArgumentError` | none | the SDK refused the arguments; nothing was sent |
| `*StreamError` | `STREAM_CONNECT_FAILED`, `STREAM_TIMEOUT`, `STREAM_CLOSED` | the live stream |
| `ErrClosed` | none | the client was closed; a trade that was on its way may have been placed |
| `context.Canceled`, `context.DeadlineExceeded` | none | the context of the call ended; a trade that was on its way may have been placed |

Secrets (API key, passwords, tokens, webhook secrets) never appear in the text of errors, nor when you print or log params, answers, clients or streams.

## Timeouts and cancellation

```go
_, err := client.Accounts.List(ctx, tickerall.WithTimeout(5*time.Second))
if errors.Is(err, tickerall.ErrServiceUnavailable) {
	fmt.Println("no answer within 5 s") // code REQUEST_TIMEOUT
}

ctx, cancel := context.WithTimeout(ctx, time.Second)
defer cancel()
_, err = client.Accounts.List(ctx)
if errors.Is(err, context.DeadlineExceeded) {
	fmt.Println("gave up")
}
```

The two work beside each other: whichever ends first ends the call. The timeout covers an attempt as a whole: finding the direct endpoint (at most half of what is left, of the context's deadline too, then the base URL is used), the request, the redirects of a read and the whole answer. When a kept session went cold, its re-arm and the one retry share the same timeout; if it runs out before the retry, or if it stays unknown whether that login worked, you get the original 409 `BROKER_ACCOUNT_NOT_HOT`, and nothing was traded. `Stream.Connect` has one deadline too: a direct endpoint that has not opened after half of it is left for the base URL.

Ending a context is safe for the other calls of the client, a queued one included, and a call that was cancelled is not retried. A trade that was already sent may still execute: the error then says that the request may have reached the API. With `context.WithCancelCause`, `errors.Is` finds your cause in the error too.

## Types

Answers are read leniently: a field the server leaves out is `nil` where the API allows it, and the zero value (`0`, `""`, `false`) otherwise, so an addition on the server never breaks a program that is already deployed.

`OutboundWebhookPayload` and `MachineWebhookPayload` are the bodies TickerAll sends to your own webhook URL: read them with `encoding/json`.

## License

MIT
