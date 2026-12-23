package tickerall_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"time"

	tickerall "github.com/TickerAll/tickerall-go"
	"github.com/coder/websocket"
)

func Example() {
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
}

func ExampleNew() {
	client, err := tickerall.New("cf_api_...",
		tickerall.WithTimeout(10*time.Second),
		tickerall.WithUserAgent("my-algo/1.0"),
		tickerall.WithOnRearm(func(accountID string) { log.Println("connected again:", accountID) }),
	)
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()
}

func ExampleSessionsService_Start() {
	session, err := client.Sessions.Start(ctx, tickerall.SessionStartParams{
		Broker:   "mt5",
		Server:   "Exness-MT5Trial7",
		Account:  tickerall.AccountNumber(12345678),
		Password: tickerall.NewSecret(password),
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(session.AccountID, session.Status, "demo:", session.IsDemo)
	// Output: acc_1 connected demo: true
}

func ExampleSessionsService_KeepAlive() {
	session, err := client.Sessions.KeepAlive(ctx, tickerall.SessionStartParams{
		Broker: "mt5", Server: "Exness-MT5Trial7", Account: tickerall.AccountNumber(12345678),
		Password: tickerall.NewSecret(password),
	})
	if err != nil {
		log.Fatal(err)
	}
	// From now on a call that finds the account cold connects it again by itself.
	fmt.Println(session.AccountID)

	client.Sessions.StopKeepAlive(session.AccountID) // no more of that
	// Output: acc_1
}

func ExampleAccountsService_Get() {
	account, err := client.Accounts.Get(ctx, accountID)
	if err != nil {
		log.Fatal(err)
	}
	if account.Online == nil {
		fmt.Println("offline:", account.Offline.Hint)
		return
	}
	for _, position := range account.Online.Positions {
		fmt.Println(position.Ticket, position.Side, position.Volume, position.Symbol)
	}
	// Output: 4072808150 BUY 0.1 EURUSDm
}

func ExampleOrdersService_Place() {
	order, err := client.Orders.Place(ctx, accountID, tickerall.PlaceOrderParams{
		Type: "market", Symbol: "EURUSDm", Side: "BUY", Volume: 0.1,
		StopLoss: new(1.08), TakeProfit: new(1.10),
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(order.Ticket, order.Status)
	// Output: 4072808150 open
}

// A pending order is not price-sensitive, so it can wait for a TickerAll that is momentarily unreachable.
func ExampleOrdersService_Place_queued() {
	order := tickerall.PlaceOrderParams{Type: "limit", Symbol: "EURUSDm", Side: "BUY", Volume: 0.1, Price: new(1.08)}
	placed, err := client.Orders.Place(ctx, accountID, order,
		tickerall.WithQueueIfReconnecting(), tickerall.WithQueueMax(30*time.Second))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(placed.Ticket)
	// Output: 4072808150
}

func ExamplePositionsService_Modify() {
	levels := tickerall.ModifyPositionParams{StopLoss: new(1.085)}
	modified, err := client.Positions.Modify(ctx, accountID, tickerall.Ticket(4072808150), levels)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(modified.Ticket)
	// Output: 4072808150
}

func ExamplePositionsService_Close() {
	half := tickerall.ClosePositionParams{Volume: new(0.05)} // leave it out to close all of it
	closed, err := client.Positions.Close(ctx, accountID, tickerall.Ticket(4072808150), half)
	if err != nil {
		log.Fatal(err)
	}
	if closed.Profit != nil { // nil = not known yet
		fmt.Println("profit", *closed.Profit)
	}
	// Output: profit 12.5
}

func ExampleCandlesService_Get() {
	bars, err := client.Candles.Get(ctx, accountID, tickerall.CandlesParams{
		Symbol: "EURUSDm", Count: new(int64(200)), Timeframe: new(tickerall.TimeframeH1),
	})
	if err != nil {
		log.Fatal(err)
	}
	for _, bar := range bars {
		fmt.Println(time.Unix(bar.Timestamp, 0).UTC().Format(time.DateTime), bar.Close)
	}
	// Output: 2026-11-09 08:00:00 1.0862
}

func ExampleHistoryService_IterateDeals() {
	params := tickerall.HistoryParams{From: tickerall.TimeText("2026-11-01")}
	for deal, err := range client.History.IterateDeals(ctx, accountID, params) {
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(deal.Ticket, deal.Entry, deal.Price)
	}
	// Output:
	// 9002 OUT 1.09
	// 9001 IN 1.0862
}

func ExampleBulkService_Place() {
	placed, err := client.Bulk.Place(ctx, []tickerall.BulkOrderInput{
		{AccountID: "acc_1", Symbol: "EURUSDm", Side: "BUY", Volume: 0.1},
		{AccountID: "acc_2", Symbol: "EURUSD", Side: "BUY", Volume: 0.2},
	})
	if err != nil {
		log.Fatal(err)
	}
	// Some can fail while the call succeeds.
	for _, result := range placed.Results {
		fmt.Println(result.AccountID, result.Status)
	}
	// Output:
	// acc_1 filled
	// acc_2 failed
}

func ExampleStreamService_Connect() {
	stream, err := client.Stream.Connect(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer stream.Close()
	if err := stream.SubscribeTicks(accountID, "EURUSDm"); err != nil {
		log.Fatal(err)
	}
	for event := range stream.Events(ctx) {
		switch event := event.(type) {
		case *tickerall.TickEvent:
			fmt.Println(event.Symbol, event.Bid, event.Ask)
			return
		case *tickerall.StreamErrorEvent:
			log.Println(event.Message)
		}
	}
	// Output: EURUSDm 1.0862 1.0863
}

func ExampleStream_WaitForTick() {
	stream, err := client.Stream.Connect(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer stream.Close()
	tick, err := stream.WaitForTick(ctx, "EURUSDm", tickerall.WaitForTickParams{AccountID: accountID})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(tick.Bid, "stale:", tick.Stale)
	// Output: 1.0862 stale: false
}

func ExampleAPIError() {
	_, err := client.Orders.Place(ctx, accountID, tickerall.PlaceOrderParams{
		Type: "market", Symbol: "EURUSDm", Side: "BUY", Volume: 5000,
	})
	var apiErr *tickerall.APIError
	switch {
	case errors.As(err, &apiErr) && apiErr.Outcome == tickerall.TradeOutcomeNotSent:
		// Nothing reached the broker: the same request can be made again.
	case errors.Is(err, tickerall.ErrServiceUnavailable),
		apiErr != nil && (apiErr.OutcomeUnknown() || apiErr.Status >= 500),
		errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded), errors.Is(err, tickerall.ErrClosed):
		// It may have run all the same: look for it, and do not order again.
	case errors.Is(err, tickerall.ErrBroker):
		fmt.Println("the broker says no:", apiErr.Code)
	case err != nil:
		log.Fatal(err)
	}
	// Output: the broker says no: BROKER_REJECTED
}

func ExamplePatch() {
	body, err := json.Marshal(tickerall.UpdateSeatParams{
		Label:     tickerall.Set("desk 7"), // change it
		RateLimit: tickerall.Null[int64](), // clear it
		// RateLimits is not named: it stays as it is.
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(body))
	// Output: {"label":"desk 7","rateLimit":null}
}

func ExampleSecret() {
	password := tickerall.NewSecret("correct horse")
	fmt.Println(password)
	fmt.Println(password.Expose())
	// Output:
	// [redacted]
	// correct horse
}

func ExampleOutboundWebhookPayload() {
	handler := func(w http.ResponseWriter, r *http.Request) {
		var event tickerall.OutboundWebhookPayload
		if err := json.NewDecoder(r.Body).Decode(&event); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		fmt.Println(event.Event, event.Symbol, event.Ticket)
	}
	http.HandleFunc("POST /tickerall", handler)
}

// ── What the examples use ──

var (
	ctx       = context.Background()
	api       = demo()
	client, _ = tickerall.New("cf_api_...", tickerall.WithBaseURL(api.URL))
	accountID = "acc_1"
	password  = "correct horse"
)

// demo is the TickerAll the examples talk to.
func demo() *httptest.Server {
	mux := http.NewServeMux()
	for route, body := range map[string]string{
		"POST /v1/sessions": `{"accountId":"acc_1","isDemo":true,"status":"connected","expiresAt":"2026-11-10T00:00:00.000Z"}`,
		"GET /v1/accounts/acc_1": `{"id":"acc_1","status":"online","positions":[
			{"ticket":4072808150,"symbol":"EURUSDm","side":"BUY","volume":0.1}]}`,
		"DELETE /v1/accounts/acc_1/positions/4072808150": `{"ticket":4072808150,"profit":12.5}`,
		"PATCH /v1/accounts/acc_1/positions/4072808150":  `{"ticket":4072808150,"stopLoss":1.085}`,
		"GET /v1/accounts/acc_1/candles":                 `{"candles":[{"timestamp":1794211200,"close":1.0862}]}`,
		"GET /v1/accounts/acc_1/deals-history": `{"deals":[{"ticket":"9002","entry":"OUT","price":1.09},
			{"ticket":"9001","entry":"IN","price":1.0862}],"hasMore":false}`,
		"POST /v1/bulk/orders": `{"results":[{"accountId":"acc_1","status":"filled","ticket":1},
			{"accountId":"acc_2","status":"failed","code":"NO_MONEY"}],"summary":{"total":2,"filled":1,"failed":1}}`,
	} {
		mux.HandleFunc(route, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, body) })
	}
	mux.HandleFunc("POST /v1/accounts/acc_1/orders", func(w http.ResponseWriter, r *http.Request) {
		var order tickerall.PlaceOrderResult
		if err := json.NewDecoder(r.Body).Decode(&order); err != nil || order.Volume > 100 {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = io.WriteString(w, `{"error":"BROKER_REJECTED","message":"Invalid volume"}`)
			return
		}
		_, _ = io.WriteString(w, `{"ticket":4072808150,"status":"open"}`)
	})
	mux.HandleFunc("GET /v1/stream", func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer conn.CloseNow()
		for {
			if _, _, err := conn.Read(ctx); err != nil {
				return
			}
			_ = conn.Write(ctx, websocket.MessageText, []byte(`{"type":"tick","accountId":"acc_1","symbol":"EURUSDm",
				"bid":1.0862,"ask":1.0863,"timestamp":"2026-11-09T08:00:00.000Z"}`))
		}
	})
	return httptest.NewServer(mux)
}
