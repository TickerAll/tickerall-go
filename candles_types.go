package tickerall

// Timeframe is a bar interval.
type Timeframe string

// The known values of [Timeframe].
const (
	// 1 minute.
	TimeframeM1 Timeframe = "M1"
	// 5 minutes.
	TimeframeM5 Timeframe = "M5"
	// 15 minutes.
	TimeframeM15 Timeframe = "M15"
	// 30 minutes.
	TimeframeM30 Timeframe = "M30"
	// 1 hour.
	TimeframeH1 Timeframe = "H1"
	// 4 hours.
	TimeframeH4 Timeframe = "H4"
	// 1 day.
	TimeframeD1 Timeframe = "D1"
	// 1 week.
	TimeframeW1 Timeframe = "W1"
	// 1 month.
	TimeframeMN1 Timeframe = "MN1"
)

// TimeBasis is the clock an answer's timestamps are on, when it is not UTC.
type TimeBasis string

// The known values of [TimeBasis].
const (
	// The broker's server clock.
	TimeBasisBroker TimeBasis = "broker"
)

// CandlesParams tells which candles to read ([CandlesService.Get]).
//
// Pass exactly one of Hours, Count, or a From + To range.
type CandlesParams struct {
	// Broker-native symbol name, e.g. "BTCUSDm".
	Symbol string
	// How many hours of history to return, counted back from now.
	Hours *float64
	// Return the N most-recent bars instead of an hours window, oldest first. Requires Timeframe (to size the
	// look-back).
	Count *int64
	// Date-range mode: start of the window. An ISO-8601 string ("2026-01-01T00:00:00Z"; a bare date
	// "2026-01-01" is 00:00:00 UTC), Unix seconds, Unix milliseconds (a number below 10^12 is read as
	// seconds), or a native time (sent as ISO-8601). Pass BOTH From and To, an alternative to Hours / Count,
	// to fetch the exact [from, to] window. To must be after From.
	From AnyTime
	// Date-range mode: end of the window, same formats as From. Required together with From.
	To AnyTime
	// Bar interval. Defaults to M5 server-side. Coarser timeframes reach further back.
	Timeframe *Timeframe
}

// Candle is one bar.
type Candle struct {
	// Bar OPEN time, Unix seconds, in UTC.
	//
	// The API has already converted it from the broker's server clock using the account's current offset, so
	// do not subtract the server time offset yourself. The one exception: while an MT4 account's offset is
	// unknown the response carries TimeBasis broker and the timestamps are on the broker's server clock.
	Timestamp int64 `json:"timestamp"`
	// Open.
	Open float64 `json:"open"`
	// High.
	High float64 `json:"high"`
	// Low.
	Low float64 `json:"low"`
	// Close.
	Close float64 `json:"close"`
	// Mirrors close.
	Bid float64 `json:"bid"`
	// The broker's per-bar tick count; nil when not known.
	TickVolume *int64 `json:"tickVolume"`
	// Spread (ask − bid) in price units, only on a bar that carries one. MT5 bars omit it: absent means
	// unknown, never 0.
	Spread *float64 `json:"spread"`
}

// ServedWindow is the window an answer covers.
type ServedWindow struct {
	// Start (ISO-8601).
	From string `json:"from"`
	// End (ISO-8601).
	To string `json:"to"`
}

// CandlesResponse is the API's answer to a candles request. [CandlesService.Get] returns its Candles.
type CandlesResponse struct {
	// The symbol.
	Symbol string `json:"symbol"`
	// Echoed in look-back mode.
	Hours *float64 `json:"hours"`
	// Echoed in date-range mode (ISO-8601).
	From *string `json:"from"`
	// Echoed in date-range mode (ISO-8601).
	To *string `json:"to"`
	// The bar interval.
	Timeframe Timeframe `json:"timeframe"`
	// The bars, oldest first.
	Candles []Candle `json:"candles"`
	// The [from, to] window actually returned (ISO-8601), or nil when empty.
	Served *ServedWindow `json:"served"`
	// Number of candles returned.
	Count *int64 `json:"count"`
	// complete when the whole window was served, otherwise floor / partial.
	Coverage *string `json:"coverage"`
	// true when the whole requested window was NOT served (partial / short). The authoritative completeness
	// signal: prefer it over Coverage / StopReason.
	Truncated *bool `json:"truncated"`
	// Why the walk stopped, e.g. fromTs (reached the window start), floor (no deeper data), deadline (worth
	// retrying), unsupported. A read that could not get any bars is not a response: it fails (503
	// HISTORY_UNAVAILABLE), and an unknown symbol fails with 404 SYMBOL_NOT_FOUND.
	StopReason *string `json:"stopReason"`
	// Present only when StopReason is unsupported.
	Note *string `json:"note"`
	// Present only on an MT4 account whose server time offset is not known yet: candle timestamps are then on
	// the broker's server clock instead of UTC, and an Hours window was counted from UTC. Absent in every
	// other case.
	TimeBasis *TimeBasis `json:"timeBasis"`
	// Plain-language explanation that comes with TimeBasis.
	TimeBasisNote *string `json:"timeBasisNote"`
}
