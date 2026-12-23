package tickerall

// RateLimitClassName is the four request classes the API meters, each in its own window.
type RateLimitClassName string

// The known values of [RateLimitClassName].
const (
	// Opening or reconnecting a broker session.
	RateLimitClassNameConnect RateLimitClassName = "connect"
	// Placing, modifying or cancelling orders.
	RateLimitClassNameOrder RateLimitClassName = "order"
	// Candle fetches.
	RateLimitClassNameCandle RateLimitClassName = "candle"
	// Every other read (account, position and history calls).
	RateLimitClassNameRead RateLimitClassName = "read"
)

// PlanTier is a plan tier.
type PlanTier string

// The known values of [PlanTier].
const (
	// Free.
	PlanTierFree PlanTier = "FREE"
	// Trader.
	PlanTierTrader PlanTier = "TRADER"
	// Pro.
	PlanTierPro PlanTier = "PRO"
	// Enterprise.
	PlanTierEnterprise PlanTier = "ENTERPRISE"
)

// MachineUptimeState tells what is known of a machine during a stretch of time.
type MachineUptimeState string

// The known values of [MachineUptimeState].
const (
	// It answered the health check.
	MachineUptimeStateReachable MachineUptimeState = "reachable"
	// It did not answer the health check.
	MachineUptimeStateUnreachable MachineUptimeState = "unreachable"
	// Nobody checked.
	MachineUptimeStateNotMeasured MachineUptimeState = "not measured"
)

// BrokerServerType tells whether a broker server is for demo or live accounts.
type BrokerServerType string

// The known values of [BrokerServerType].
const (
	// Demo accounts.
	BrokerServerTypeDemo BrokerServerType = "demo"
	// Live accounts.
	BrokerServerTypeLive BrokerServerType = "live"
)

// BrokerDiscovery tells whether the broker directory answered.
type BrokerDiscovery string

// The known values of [BrokerDiscovery].
const (
	// The directory answered and brokers is every match (empty = no broker name starts with the query).
	BrokerDiscoveryOK BrokerDiscovery = "ok"
	// The directory could not be reached just now; brokers is empty and says nothing about the query: retry
	// later.
	BrokerDiscoveryFailed BrokerDiscovery = "failed"
)

// RateLimitClass is one request class's live rate-limit budget on your tier.
type RateLimitClass struct {
	// Which request class this budget applies to.
	Class RateLimitClassName `json:"class"`
	// Requests allowed per window for this class on your tier.
	Limit int64 `json:"limit"`
	// Requests still available in the current window right now.
	Remaining int64 `json:"remaining"`
	// Seconds until this class's window resets.
	ResetSeconds int64 `json:"resetSeconds"`
}

// RateLimitSnapshot is your current rate-limit snapshot: the per-class request budgets for your plan's tier
// and how much of each is left. Returned by [Client.GetRateLimits].
//
// Every API response also carries RateLimit-Limit, RateLimit-Remaining and RateLimit-Reset headers for the
// class that request fell into.
type RateLimitSnapshot struct {
	// Your plan tier.
	Tier PlanTier `json:"tier"`
	// The metering window length, in seconds.
	WindowSeconds int64 `json:"windowSeconds"`
	// One entry per request class: always connect, order, candle, read.
	Classes []RateLimitClass `json:"classes"`
}

// MachineBroker is one broker server on the machine: your accounts there and the last login, from the held
// sessions.
type MachineBroker struct {
	// The broker's server name.
	Server string `json:"server"`
	// Your accounts on the machine at this server.
	Accounts int64 `json:"accounts"`
	// Logins; nil = not measured.
	Logins *int64 `json:"logins"`
	// Failed logins; nil = not measured.
	FailedLogins *int64 `json:"failedLogins"`
	// Median connect time in milliseconds; nil until measured.
	ConnectP50Ms *float64 `json:"connectP50Ms"`
	// 95th-percentile connect time in milliseconds; nil until measured.
	ConnectP95Ms *float64 `json:"connectP95Ms"`
	// The last login (ISO-8601 UTC).
	LastLoginAt *string `json:"lastLoginAt"`
	// The last failed login (ISO-8601 UTC).
	LastFailureAt *string `json:"lastFailureAt"`
	// The code of the last failed login.
	LastFailureCode *string `json:"lastFailureCode"`
}

// MachineDrop is a connection drop.
type MachineDrop struct {
	// When it dropped (ISO-8601 UTC).
	At *string `json:"at"`
	// When the connection was back (ISO-8601 UTC).
	EndedAt *string `json:"endedAt"`
	// What caused it.
	Cause *string `json:"cause"`
	// The reason given for it.
	Reason *string `json:"reason"`
}

// MachineAccountSession is one of your accounts held on the machine.
type MachineAccountSession struct {
	// The account's id.
	AccountID string `json:"accountId"`
	// The broker's server name.
	Server string `json:"server"`
	// The broker login.
	Login string `json:"login"`
	// The broker session is warm.
	Online bool `json:"online"`
	// Connected since (ISO-8601 UTC).
	ConnectedSince *string `json:"connectedSince"`
	// Connection drops in the last 24 h; nil when the record does not reach that far.
	Reconnects24h *int64 `json:"reconnects24h"`
	// Connection drops in the last 7 days; nil when the record does not reach that far.
	Reconnects7d *int64 `json:"reconnects7d"`
	// The newest drop since Machine.DropsSince; nil = none since then.
	LastDrop *MachineDrop `json:"lastDrop"`
}

// MachineAccounts is the accounts on a machine against its capacity.
type MachineAccounts struct {
	// Your own accounts held on the machine.
	Count int64 `json:"count"`
	// How many it can hold.
	Capacity int64 `json:"capacity"`
}

// MachineNetwork is a machine's network figures.
type MachineNetwork struct {
	// Reserved: currently nil.
	PingMs *float64 `json:"pingMs"`
	// Reserved: currently nil.
	APIP50Ms *float64 `json:"apiP50Ms"`
	// Reserved: currently nil.
	APIP95Ms *float64 `json:"apiP95Ms"`
	// Bytes per second sent over DataWindowMs, between the last two probes.
	DataUpBps *float64 `json:"dataUpBps"`
	// Bytes per second received over DataWindowMs, between the last two probes.
	DataDownBps *float64 `json:"dataDownBps"`
	// The window the two rates cover, in milliseconds.
	DataWindowMs *int64 `json:"dataWindowMs"`
	// Bytes sent since boot.
	DataUpBytesSinceBoot *int64 `json:"dataUpBytesSinceBoot"`
	// Bytes received since boot.
	DataDownBytesSinceBoot *int64 `json:"dataDownBytesSinceBoot"`
	// Reserved: currently nil.
	DataUpBytesMonth *int64 `json:"dataUpBytesMonth"`
	// Reserved: currently nil.
	DataDownBytesMonth *int64 `json:"dataDownBytesMonth"`
}

// MachineTrades holds the trades a machine answered (2xx) since Machine.StatsSince.
//
// Latency per path: a call made to the machine directly is its answer time; a call through api.tickerall.com
// is the round trip from the service to the machine and back.
type MachineTrades struct {
	// How many; nil (not 0) when not known.
	Count *int64 `json:"count"`
	// Median latency in milliseconds; nil when Count is 0.
	P50Ms *float64 `json:"p50Ms"`
	// 95th-percentile latency in milliseconds; nil when Count is 0.
	P95Ms *float64 `json:"p95Ms"`
}

// Machine is one dedicated machine, as measured. nil = not measured (never a guessed value); 0 is a real 0.
type Machine struct {
	// Stable machine id (mch_…).
	ID string `json:"id"`
	// true while the machine serves; false when it does not; nil when nothing runs there to say.
	Online *bool `json:"online"`
	// Whether the last health probe reached the machine; nil when it was never probed.
	Reachable *bool `json:"reachable"`
	// When it was last probed (ISO-8601 UTC).
	ProbedAt *string `json:"probedAt"`
	// Boot time of the machine, from the last answered probe.
	UpSince *string `json:"upSince"`
	// Share of the measured time in the last 30 days the machine answered the health check; nil until that
	// record reaches 30 days back.
	Uptime30dPct *float64 `json:"uptime30dPct"`
	// The build the machine runs.
	Version *string `json:"version"`
	// When the machine last reported (ISO-8601 UTC).
	LastReportAt *string `json:"lastReportAt"`
	// The next scheduled update of the machine; nil when none is scheduled.
	NextMaintenanceAt *string `json:"nextMaintenanceAt"`
	// Reserved: currently nil.
	EgressIPs []string `json:"egressIps,omitzero"`
	// Your accounts on it, against its capacity.
	Accounts MachineAccounts `json:"accounts"`
	// Network figures.
	Network MachineNetwork `json:"network"`
	// Trade counts and latency.
	Trades MachineTrades `json:"trades"`
	// One entry per broker server.
	Brokers []MachineBroker `json:"brokers"`
	// One entry per account held.
	AccountSessions []MachineAccountSession `json:"accountSessions"`
	// Trades are counted from here (the last 24 h at most).
	StatsSince *string `json:"statsSince"`
	// Drops (LastDrop) are complete from here: 7 days back, or less when the record is shorter.
	DropsSince *string `json:"dropsSince"`
}

// MachineHealth is returned by [Client.GetMachine].
type MachineHealth struct {
	// Your dedicated machines.
	Machines []Machine `json:"machines"`
	// When it was measured (ISO-8601 UTC).
	MeasuredAt string `json:"measuredAt"`
}

// MachineUptimeSegment is a stretch of the month: the machine answered the health check, did not, or was not
// checked.
type MachineUptimeSegment struct {
	// Start (ISO-8601 UTC).
	From string `json:"from"`
	// End (ISO-8601 UTC).
	To string `json:"to"`
	// What is known of the machine in between.
	State MachineUptimeState `json:"state"`
}

// MachineUptime is one machine's month. Time not measured is never counted as up or down.
type MachineUptime struct {
	// The machine's id.
	ID string `json:"id"`
	// Milliseconds it answered.
	ReachableMs int64 `json:"reachableMs"`
	// Milliseconds it did not answer.
	UnreachableMs int64 `json:"unreachableMs"`
	// Milliseconds nobody checked.
	NotMeasuredMs int64 `json:"notMeasuredMs"`
	// Reachable ÷ (reachable + unreachable); nil when nothing was measured.
	UptimePct *float64 `json:"uptimePct"`
	// How many times it stopped answering.
	Outages int64 `json:"outages"`
	// Every stretch of the month.
	Segments []MachineUptimeSegment `json:"segments"`
}

// MachineUptimeReport is returned by [Client.GetMachineUptime]: a UTC month, up to now.
type MachineUptimeReport struct {
	// The month, e.g. 2026-12.
	Month string `json:"month"`
	// Start of the report (ISO-8601 UTC).
	From string `json:"from"`
	// End of the report (ISO-8601 UTC).
	To string `json:"to"`
	// When it was measured (ISO-8601 UTC).
	MeasuredAt string `json:"measuredAt"`
	// One entry per machine.
	Machines []MachineUptime `json:"machines"`
}

// BrokerSearchServer is one MT5 server in a broker search answer.
type BrokerSearchServer struct {
	// The server name to pass to [SessionsService.Start].
	Name string `json:"name"`
	// Demo or live when the server NAME says so (Demo/Trial/Contest, Real/Live); nil when it does not. Read
	// from the name only: the account's own status is IsDemo on connect.
	Type *BrokerServerType `json:"type"`
}

// BrokerSearchBroker is one broker company in a broker search answer.
type BrokerSearchBroker struct {
	// The company name.
	Company string `json:"company"`
	// The platform. The directory lists MT5 servers only.
	Platform BrokerName `json:"platform"`
	// Its servers.
	Servers []BrokerSearchServer `json:"servers"`
}

// BrokerSearchResult is returned by [Client.SearchBrokers].
type BrokerSearchResult struct {
	// The query as searched (trimmed, inner spaces collapsed).
	Query string `json:"query"`
	// Whether the directory answered.
	Discovery BrokerDiscovery `json:"discovery"`
	// The matches.
	Brokers []BrokerSearchBroker `json:"brokers"`
}
