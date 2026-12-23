package tickerall

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strconv"
)

// CandlesService reads historical candles.
type CandlesService struct{ core *core }

// Get fetches historical OHLC candles for a symbol from one of your broker accounts.
//
// Candles are read from the account's own live broker connection, so pass the id of a connected account. Bound the
// series by EXACTLY ONE of: Hours (a look-back window); Count (the N most-recent bars: requires Timeframe, returns
// the most recent Count bars oldest first); or a From + To date range (ISO-8601, Unix seconds, Unix milliseconds or a
// native time: returns the exact [from, to] window). Anything else fails with an [ArgumentError] before any request
// is made.
//
// Coarser timeframes reach further back; a single request returns as much history as fits in a few seconds. Deep
// look-backs don't disturb your live tick stream. Prices are bid;
// Spread is present only on a bar that carries one, and MT5 bars never do (nil, not 0). Timestamp is already UTC.
func (s *CandlesService) Get(ctx context.Context, accountID string, params CandlesParams, opts ...CallOption) ([]Candle, error) {
	req := get("/v1/accounts/{}/candles", accountID).directly(accountID)
	last, err := params.query(req)
	if err != nil {
		return nil, err
	}
	body, err := call[CandlesResponse](ctx, s.core, req, opts)
	if err != nil {
		return nil, err
	}
	bars := body.Candles
	if last > 0 {
		slices.SortStableFunc(bars, func(a, b Candle) int { return cmp.Compare(a.Timestamp, b.Timestamp) })
		bars = bars[max(0, len(bars)-last):]
	}
	return bars, nil
}

var timeframeMinutes = map[Timeframe]float64{
	TimeframeM1: 1, TimeframeM5: 5, TimeframeM15: 15, TimeframeM30: 30, TimeframeH1: 60, TimeframeH4: 240,
	TimeframeD1: 1_440, TimeframeW1: 10_080, TimeframeMN1: 43_200,
}

// query fills in the query, and returns how many of the last bars to keep; 0 = all of them.
func (p CandlesParams) query(req *request) (last int, err error) {
	refuse := func(message string) (int, error) { return 0, argumentErrorf("Candles.Get: %s", message) }
	var timeframe Timeframe
	if p.Timeframe != nil {
		timeframe = *p.Timeframe
	}
	req.add("symbol", p.Symbol)
	if !isNil(p.From) || !isNil(p.To) {
		if isNil(p.From) || isNil(p.To) {
			return refuse("date-range mode requires both From and To")
		}
		if p.Hours != nil || p.Count != nil {
			return refuse("pass a From + To range OR Hours / Count, not both")
		}
		req.addTime("from", p.From).addTime("to", p.To)
	} else {
		var hours float64
		switch {
		case (p.Hours == nil) == (p.Count == nil):
			return refuse("pass exactly one of Hours or Count")
		case p.Hours != nil:
			if hours = *p.Hours; math.IsNaN(hours) || math.IsInf(hours, 0) {
				return refuse("Hours is not a finite number")
			}
		default:
			if *p.Count <= 0 {
				return refuse("Count must be a positive integer")
			}
			if timeframe == "" {
				return refuse("Count requires Timeframe")
			}
			minutes, ok := timeframeMinutes[timeframe]
			if !ok {
				return refuse("Count requires a Timeframe this version of the SDK knows")
			}
			last = int(min(*p.Count, math.MaxInt32))
			// Three times the span: markets close.
			hours = max(72, math.Floor(float64(*p.Count)*minutes/60*3)+1)
		}
		req.add("hours", strconv.FormatFloat(hours, 'f', -1, 64))
	}
	if timeframe != "" {
		req.add("timeframe", string(timeframe))
	}
	return last, nil
}
