package tickerall

// CopySizingMethod tells how a follower's volume is derived from the master's.
type CopySizingMethod string

// The known values of [CopySizingMethod].
const (
	// In proportion to the two accounts.
	CopySizingMethodProportional CopySizingMethod = "proportional"
	// The master's volume times a factor.
	CopySizingMethodMultiplier CopySizingMethod = "multiplier"
	// Fixed lots.
	CopySizingMethodFixed CopySizingMethod = "fixed"
	// A risk percentage.
	CopySizingMethodRiskPercent CopySizingMethod = "risk_percent"
)

// CopyFailurePolicy tells what to do when a mirrored action fails.
type CopyFailurePolicy string

// The known values of [CopyFailurePolicy].
const (
	// Try again.
	CopyFailurePolicyRetry CopyFailurePolicy = "retry"
	// Leave it.
	CopyFailurePolicySkip CopyFailurePolicy = "skip"
)

// CopyResult is the outcome of a mirrored action.
type CopyResult string

// The known values of [CopyResult].
const (
	// Mirrored.
	CopyResultOK CopyResult = "ok"
	// Not mirrored, by a rule of the follower's config.
	CopyResultSkipped CopyResult = "skipped"
	// Not mirrored: it failed.
	CopyResultFailed CopyResult = "failed"
)

// CopyFollowerConfig is a follower's mutable config ([CopyService.UpdateFollower]).
//
// On an update only the fields you set change; a nullable field accepts Patch.Null to clear it.
type CopyFollowerConfig struct {
	// Whether the follower copies.
	Enabled *bool `json:"enabled,omitzero"`
	// How the volume is derived from the master's.
	SizingMethod *CopySizingMethod `json:"sizingMethod,omitzero"`
	// Turn every trade around: a master buy is copied as a sell.
	Reverse *bool `json:"reverse,omitzero"`
	// Copy only these symbols.
	SymbolAllow []string `json:"symbolAllow,omitzero"`
	// Never copy these symbols.
	SymbolBlock []string `json:"symbolBlock,omitzero"`
	// Multiplier factor, fixed lots or risk %: the meaning depends on SizingMethod.
	SizingValue Patch[float64] `json:"sizingValue,omitzero"`
	// The smallest volume to copy.
	MinLot Patch[float64] `json:"minLot,omitzero"`
	// The largest volume to copy.
	MaxLot Patch[float64] `json:"maxLot,omitzero"`
	// The most copied trades open at once.
	MaxOpenTrades Patch[int64] `json:"maxOpenTrades,omitzero"`
	// The most lots open at once.
	MaxExposureLots Patch[float64] `json:"maxExposureLots,omitzero"`
	// Stop copying for the day after this loss.
	DailyLossStop Patch[float64] `json:"dailyLossStop,omitzero"`
	// The most slippage to accept, in pips.
	MaxSlippagePips Patch[float64] `json:"maxSlippagePips,omitzero"`
	// Ignore master trades below this volume.
	MinMasterLot Patch[float64] `json:"minMasterLot,omitzero"`
	// Wait this long (ms) before copying.
	CopyDelayMs Patch[int64] `json:"copyDelayMs,omitzero"`
	// Maps a master symbol to the follower's broker-native symbol.
	SymbolOverrides Patch[map[string]string] `json:"symbolOverrides,omitzero"`
}

// CopyFollowerInput is a follower to attach to a copy set: its account plus an optional config. A field left
// out takes the server's default.
type CopyFollowerInput struct {
	// The follower account's id.
	FollowerAccountID string `json:"followerAccountId"`
	// Whether the follower copies.
	Enabled *bool `json:"enabled,omitzero"`
	// How the volume is derived from the master's.
	SizingMethod *CopySizingMethod `json:"sizingMethod,omitzero"`
	// Turn every trade around: a master buy is copied as a sell.
	Reverse *bool `json:"reverse,omitzero"`
	// Copy only these symbols.
	SymbolAllow []string `json:"symbolAllow,omitzero"`
	// Never copy these symbols.
	SymbolBlock []string `json:"symbolBlock,omitzero"`
	// Multiplier factor, fixed lots or risk %: the meaning depends on SizingMethod.
	SizingValue Patch[float64] `json:"sizingValue,omitzero"`
	// The smallest volume to copy.
	MinLot Patch[float64] `json:"minLot,omitzero"`
	// The largest volume to copy.
	MaxLot Patch[float64] `json:"maxLot,omitzero"`
	// The most copied trades open at once.
	MaxOpenTrades Patch[int64] `json:"maxOpenTrades,omitzero"`
	// The most lots open at once.
	MaxExposureLots Patch[float64] `json:"maxExposureLots,omitzero"`
	// Stop copying for the day after this loss.
	DailyLossStop Patch[float64] `json:"dailyLossStop,omitzero"`
	// The most slippage to accept, in pips.
	MaxSlippagePips Patch[float64] `json:"maxSlippagePips,omitzero"`
	// Ignore master trades below this volume.
	MinMasterLot Patch[float64] `json:"minMasterLot,omitzero"`
	// Wait this long (ms) before copying.
	CopyDelayMs Patch[int64] `json:"copyDelayMs,omitzero"`
	// Maps a master symbol to the follower's broker-native symbol.
	SymbolOverrides Patch[map[string]string] `json:"symbolOverrides,omitzero"`
}

// CopyCreateSetInput is a copy set to create ([CopyService.CreateSet]).
type CopyCreateSetInput struct {
	// The set's name.
	Name string `json:"name"`
	// The master account's id.
	MasterAccountID string `json:"masterAccountId"`
	// What to do when a mirrored action fails.
	FailurePolicy *CopyFailurePolicy `json:"failurePolicy,omitzero"`
	// The followers to attach.
	Followers []CopyFollowerInput `json:"followers,omitzero"`
	// Outbound copy-event webhook: a public https:// URL that receives an HMAC-signed POST per mirror
	// outcome.
	WebhookURL Patch[string] `json:"webhookUrl,omitzero"`
	// HMAC-SHA256 signing key for the X-Tickerall-Signature header (16+ chars). Write-only: never returned.
	WebhookSecret Patch[Secret] `json:"webhookSecret,omitzero"`
}

// CopyUpdateSetInput holds the changes to a copy set ([CopyService.UpdateSet]). Only the fields you set
// change.
type CopyUpdateSetInput struct {
	// The set's name.
	Name *string `json:"name,omitzero"`
	// What to do when a mirrored action fails.
	FailurePolicy *CopyFailurePolicy `json:"failurePolicy,omitzero"`
	// Arm (true) or pause (false) the whole set.
	Enabled *bool `json:"enabled,omitzero"`
	// Set (https:// URL) or clear (null) the outbound copy-event webhook.
	WebhookURL Patch[string] `json:"webhookUrl,omitzero"`
	// Set or clear (null) the HMAC-SHA256 signing key. Write-only.
	WebhookSecret Patch[Secret] `json:"webhookSecret,omitzero"`
}

// CopyLogOptions holds the paging of [CopyService.GetLog].
type CopyLogOptions struct {
	// Max entries per page.
	Limit *int64
	// The previous page's NextBefore, to get the next (older) page.
	Before *string
}

// CopyFollower is a follower row as returned by the API.
type CopyFollower struct {
	// The follower's id.
	ID string `json:"id"`
	// The set it belongs to.
	CopySetID string `json:"copySetId"`
	// The follower account's id.
	FollowerAccountID string `json:"followerAccountId"`
	// Whether the follower copies.
	Enabled bool `json:"enabled"`
	// How the volume is derived from the master's.
	SizingMethod CopySizingMethod `json:"sizingMethod"`
	// Multiplier factor, fixed lots or risk %, by SizingMethod.
	SizingValue *float64 `json:"sizingValue"`
	// The smallest volume to copy.
	MinLot *float64 `json:"minLot"`
	// The largest volume to copy.
	MaxLot *float64 `json:"maxLot"`
	// The most copied trades open at once.
	MaxOpenTrades *int64 `json:"maxOpenTrades"`
	// The most lots open at once.
	MaxExposureLots *float64 `json:"maxExposureLots"`
	// Only these symbols are copied.
	SymbolAllow []string `json:"symbolAllow"`
	// These symbols are never copied.
	SymbolBlock []string `json:"symbolBlock"`
	// Copying stops for the day after this loss.
	DailyLossStop *float64 `json:"dailyLossStop"`
	// Every trade is turned around.
	Reverse bool `json:"reverse"`
	// The most slippage accepted, in pips.
	MaxSlippagePips *float64 `json:"maxSlippagePips"`
	// Master trades below this volume are ignored.
	MinMasterLot *float64 `json:"minMasterLot"`
	// The wait before copying (ms).
	CopyDelayMs *int64 `json:"copyDelayMs"`
	// Maps a master symbol to the follower's broker-native symbol.
	SymbolOverrides map[string]string `json:"symbolOverrides,omitzero"`
	// Master tickets this follower no longer follows.
	DetachedTickets []TicketText `json:"detachedTickets"`
	// When it was attached (ISO-8601 UTC).
	CreatedAt string `json:"createdAt"`
	// When it last changed (ISO-8601 UTC).
	UpdatedAt string `json:"updatedAt"`
}

// CopySet is a copy set: a master account and its followers.
type CopySet struct {
	// The set's id.
	ID string `json:"id"`
	// The owner's id.
	OwnerID string `json:"ownerId"`
	// The set's name.
	Name string `json:"name"`
	// The master account's id.
	MasterAccountID string `json:"masterAccountId"`
	// Armed (true) or paused (false).
	Enabled bool `json:"enabled"`
	// What happens when a mirrored action fails.
	FailurePolicy CopyFailurePolicy `json:"failurePolicy"`
	// The configured outbound copy-event webhook URL, or nil.
	WebhookURL *string `json:"webhookUrl"`
	// Whether an HMAC signing secret is set (the secret itself is never returned).
	HasWebhookSecret bool `json:"hasWebhookSecret"`
	// When it was created (ISO-8601 UTC).
	CreatedAt string `json:"createdAt"`
	// When it last changed (ISO-8601 UTC).
	UpdatedAt string `json:"updatedAt"`
	// The followers.
	Followers []CopyFollower `json:"followers"`
}

// CopySetCount tells what a [CopySetSummary] counts.
type CopySetCount struct {
	// How many followers the set has.
	Followers int64 `json:"followers"`
}

// CopySetSummary is a copy set in a list response: with a follower count, not the list.
type CopySetSummary struct {
	// The set's id.
	ID string `json:"id"`
	// The owner's id.
	OwnerID string `json:"ownerId"`
	// The set's name.
	Name string `json:"name"`
	// The master account's id.
	MasterAccountID string `json:"masterAccountId"`
	// Armed (true) or paused (false).
	Enabled bool `json:"enabled"`
	// What happens when a mirrored action fails.
	FailurePolicy CopyFailurePolicy `json:"failurePolicy"`
	// The configured outbound copy-event webhook URL, or nil.
	WebhookURL *string `json:"webhookUrl"`
	// Whether an HMAC signing secret is set (the secret itself is never returned).
	HasWebhookSecret bool `json:"hasWebhookSecret"`
	// When it was created (ISO-8601 UTC).
	CreatedAt string `json:"createdAt"`
	// When it last changed (ISO-8601 UTC).
	UpdatedAt string `json:"updatedAt"`
	// The follower count (_count on the wire).
	Count CopySetCount `json:"_count"`
}

// CopySetsResponse is the answer of the copy-sets endpoint.
type CopySetsResponse struct {
	// Your copy sets.
	Sets []CopySetSummary `json:"sets"`
}

// CopyFollowerStats is the per-follower rollup in a [CopyService.GetStats] response.
type CopyFollowerStats struct {
	// The follower account's id.
	FollowerAccountID string `json:"followerAccountId"`
	// Whether the follower copies.
	Enabled bool `json:"enabled"`
	// How the volume is derived from the master's.
	SizingMethod CopySizingMethod `json:"sizingMethod"`
	// Actions mirrored.
	OK int64 `json:"ok"`
	// Actions skipped.
	Skipped int64 `json:"skipped"`
	// Actions failed.
	Failed int64 `json:"failed"`
	// Copied positions open now.
	OpenPositions int64 `json:"openPositions"`
	// Mean latency in milliseconds.
	AvgLatencyMs *float64 `json:"avgLatencyMs"`
}

// CopyStatsSet is the set a [CopyStats] is about.
type CopyStatsSet struct {
	// The set's id.
	ID string `json:"id"`
	// The set's name.
	Name string `json:"name"`
	// Armed (true) or paused (false).
	Enabled bool `json:"enabled"`
	// The master account's id.
	MasterAccountID string `json:"masterAccountId"`
	// What happens when a mirrored action fails.
	FailurePolicy CopyFailurePolicy `json:"failurePolicy"`
	// How many followers it has.
	FollowerCount int64 `json:"followerCount"`
}

// CopyStatsTotals holds the totals over every follower of a set.
type CopyStatsTotals struct {
	// Actions mirrored.
	OK int64 `json:"ok"`
	// Actions skipped.
	Skipped int64 `json:"skipped"`
	// Actions failed.
	Failed int64 `json:"failed"`
	// The share of actions mirrored.
	ReplicationRate *float64 `json:"replicationRate"`
}

// CopyStats is the answer of [CopyService.GetStats].
type CopyStats struct {
	// The set.
	Set CopyStatsSet `json:"set"`
	// Totals over every follower.
	Totals CopyStatsTotals `json:"totals"`
	// How many actions of each kind.
	ByAction map[string]int64 `json:"byAction"`
	// One entry per follower.
	Followers []CopyFollowerStats `json:"followers"`
}

// CopyLogEntry is one entry in the copy log: a mirrored action and its outcome.
type CopyLogEntry struct {
	// The entry's id.
	ID string `json:"id"`
	// The set's id.
	CopySetID string `json:"copySetId"`
	// The follower account's id.
	FollowerAccountID *string `json:"followerAccountId"`
	// What was mirrored.
	Action string `json:"action"`
	// The master's ticket.
	MasterTicket *TicketText `json:"masterTicket"`
	// The follower's ticket.
	FollowerTicket *TicketText `json:"followerTicket"`
	// The master's symbol.
	Symbol *string `json:"symbol"`
	// The follower's symbol.
	MappedSymbol *string `json:"mappedSymbol"`
	// Volume in lots.
	Volume *float64 `json:"volume"`
	// The outcome.
	Result CopyResult `json:"result"`
	// Why it was skipped or failed.
	Reason *string `json:"reason"`
	// Milliseconds from the master's action to the follower's.
	LatencyMs *float64 `json:"latencyMs"`
	// The master's price.
	MasterPrice *float64 `json:"masterPrice"`
	// The follower's price.
	FollowerPrice *float64 `json:"followerPrice"`
	// When it happened (ISO-8601 UTC).
	CreatedAt string `json:"createdAt"`
}

// CopyLogPage is one page of the copy log ([CopyService.GetLog]).
type CopyLogPage struct {
	// The entries, newest first.
	Entries []CopyLogEntry `json:"entries"`
	// Pass as before to fetch the next (older) page; nil at the end.
	NextBefore *string `json:"nextBefore"`
}
