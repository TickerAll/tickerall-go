package tickerall

import (
	"bytes"
	"encoding/json"
	"reflect"
)

// AccountStatusListing is the registration lifecycle of a listed account.
type AccountStatusListing string

// The known values of [AccountStatusListing].
const (
	// Registered, not connected yet.
	AccountStatusListingPending AccountStatusListing = "PENDING"
	// Connected.
	AccountStatusListingConnected AccountStatusListing = "CONNECTED"
	// Active.
	AccountStatusListingActive AccountStatusListing = "ACTIVE"
	// Cooled down: still registered.
	AccountStatusListingCooled AccountStatusListing = "COOLED"
	// Refused.
	AccountStatusListingRejected AccountStatusListing = "REJECTED"
)

// AlwaysHotState is the derived always-hot lifecycle for a listed account.
type AlwaysHotState string

// The known values of [AlwaysHotState].
const (
	// Not configured always-hot.
	AlwaysHotStateOff AlwaysHotState = "off"
	// Always-hot, with a live connection.
	AlwaysHotStateActive AlwaysHotState = "active"
	// Configured always-hot but no live connection (TickerAll restarted / credentials lost): re-warm it with
	// [AccountsService.Reconnect].
	AlwaysHotStateNeedsRearm AlwaysHotState = "needs-rearm"
)

// RememberChoice is one account's remembered-credentials choice.
type RememberChoice string

// The known values of [RememberChoice].
const (
	// Remember it, even with the account-wide switch off.
	RememberChoiceOn RememberChoice = "on"
	// Never remember it.
	RememberChoiceOff RememberChoice = "off"
	// Follow the account-wide setting.
	RememberChoiceInherit RememberChoice = "inherit"
)

// MigrationStatus tells whether a terminal-type switch happened.
type MigrationStatus string

// The known values of [MigrationStatus].
const (
	// The account was already on the requested terminal type.
	MigrationStatusNoop MigrationStatus = "noop"
	// The account switched.
	MigrationStatusMigrated MigrationStatus = "migrated"
	// The account has no live connection: the choice is stored, and its next connect uses it.
	MigrationStatusPersistedCold MigrationStatus = "persisted-cold"
)

// AccountLiveStatus tells whether an account's live figures were read.
type AccountLiveStatus string

// The known values of [AccountLiveStatus].
const (
	// Connected, live figures read.
	AccountLiveStatusOnline AccountLiveStatus = "online"
	// Not connected, or the figures could not be read just now.
	AccountLiveStatusOffline AccountLiveStatus = "offline"
)

// SpecSource tells where a symbol spec comes from.
type SpecSource string

// The known values of [SpecSource].
const (
	// The broker pushed it: authoritative.
	SpecSourceBroker SpecSource = "broker"
	// Estimated by TickerAll: best-effort.
	SpecSourceDerived SpecSource = "derived"
	// MT4: a placeholder 0.01 / 0.01 / 100. Validate leniently, the broker decides at order time.
	SpecSourceDefault SpecSource = "default"
)

// TickValueSource tells where the deposit-currency tick value comes from.
type TickValueSource string

// The known values of [TickValueSource].
const (
	// Given by the broker.
	TickValueSourceWire TickValueSource = "wire"
	// Derived.
	TickValueSourceHeuristic TickValueSource = "heuristic"
	// Derived.
	TickValueSourceOverride TickValueSource = "override"
)

// MigrateParams holds optional settings of [AccountsService.Migrate].
type MigrateParams struct {
	// The broker's web-terminal URL: required to migrate to Web, unless one is already cached on the account
	// from a prior web connect.
	WebTerminalURL *string `json:"webTerminalUrl,omitzero"`
	// An explicit WebSocket endpoint override.
	WebEndpoint *string `json:"webEndpoint,omitzero"`
}

// RememberPasswordParams holds the options of [AccountsService.RememberPassword].
type RememberPasswordParams struct {
	// The consent the account holder gave, word for word; required to turn it on.
	ConsentText *string `json:"consentText,omitzero"`
}

// ReconnectParams holds optional settings of [AccountsService.Reconnect].
type ReconnectParams struct {
	// The broker password. Omit it only for an account that has a remembered password (opt-in remembered
	// credentials, Pro and Enterprise), or with SessionToken.
	Password Secret `json:"password,omitzero"`
	// Pin a stable device identity (see SessionStartParams.StableDevice).
	StableDevice *bool `json:"stableDevice,omitzero"`
	// Change the terminal type; the account's persisted one is used when left out.
	TerminalType *TerminalType `json:"terminalType,omitzero"`
	// Change the web-terminal URL, or supply it on a broker's first web connect.
	WebTerminalURL *string `json:"webTerminalUrl,omitzero"`
	// An explicit WebSocket endpoint override.
	WebEndpoint *string `json:"webEndpoint,omitzero"`
	// The account's session token, instead of the password.
	SessionToken Secret `json:"sessionToken,omitzero"`
}

// AccountMigration is the result of [AccountsService.Migrate].
type AccountMigration struct {
	// The account's id.
	ID string `json:"id"`
	// The terminal type in force: after a successful switch, the new one.
	TerminalType TerminalType `json:"terminalType"`
	// noop = the account was already on the requested terminal type.
	Status MigrationStatus `json:"status"`
	// true = the broker closed the old connection during the switch. The new one was up already: nothing to do. nil
	// when it did not.
	OldSessionDropped *bool `json:"oldSessionDropped"`
}

// AccountKeyMigration is the result of [AccountsService.MigrateKey].
type AccountKeyMigration struct {
	// The account's id.
	ID string `json:"id"`
	// The account's new owner: nil = shared, otherwise the isolated API key id it now belongs to.
	OwnerAPIKeyID *string `json:"ownerApiKeyId"`
	// Whether an isolated key owns the account (OwnerAPIKeyID is set).
	Isolated bool `json:"isolated"`
	// The live connection: migration never drops it, so a warm account stays warm.
	Hot bool `json:"hot"`
	// false = it was already where you asked (a no-op).
	Migrated bool `json:"migrated"`
}

// AccountListing is one account of your roster ([AccountsService.List]).
type AccountListing struct {
	// The account's id.
	ID string `json:"id"`
	// The platform.
	Broker BrokerName `json:"broker"`
	// The broker's server name.
	Server string `json:"server"`
	// The broker login, MASKED for display (e.g. "****5678"). The full number is held server-side: use
	// [AccountsService.Reconnect] to re-warm by id without re-entering it.
	AccountNumber string `json:"accountNumber"`
	// Whether it is a demo account.
	IsDemo bool `json:"isDemo"`
	// The broker's account DISPLAY NAME (the holder name the broker returns on the warm login). Cached per
	// account from the first connection that reports it; nil until then. Pair it with Alias and ID: pick
	// which to show in your UI.
	Name *string `json:"name"`
	// Your own custom ALIAS for this account, set with [AccountsService.SetAlias] and stored server-side (so
	// it is the same across every device and API client). nil when unset.
	Alias *string `json:"alias"`
	// The broker's own account group (e.g. "demo\\Standard", "real\\Raw-USD"): the best account-type signal
	// available. Cached per account from the first connection or trade the broker reports it on; nil until
	// then.
	Group *string `json:"group"`
	// Broker server-local offset from UTC in seconds, last measured on this account (MT4 and MT5); nil until
	// known, 0 = a UTC server.
	ServerTimeOffsetSeconds *int64 `json:"serverTimeOffsetSeconds"`
	// Registration lifecycle of the roster row, NOT live broker hotness. A row stays registered while its
	// connection is cold. For "is this queryable right now?", read Hot, not this.
	Status AccountStatusListing `json:"status"`
	// Live broker-session hotness: true only when the connection is warm and queryable. When false, reads and
	// trades answer 409 BROKER_ACCOUNT_NOT_HOT: re-warm with [AccountsService.Reconnect]. THIS is the field
	// to gate on.
	Hot bool `json:"hot"`
	// true = the broker login is read-only (an investor password): reads work, a trade answers 409 BROKER_READ_ONLY.
	// nil = not known, as while the account is not connected.
	ReadOnly *bool `json:"readOnly"`
	// The margin model. nil = not known: the account is not connected or has only just connected, or it is an MT4
	// account.
	MarginMode *MarginMode `json:"marginMode"`
	// Derived always-hot lifecycle: off, active or needs-rearm.
	AlwaysHotState AlwaysHotState `json:"alwaysHotState"`
	// This account's own remembered-credentials choice; inherit follows the account-wide setting. Set it with
	// [AccountsService.RememberPassword].
	RememberChoice *RememberChoice `json:"rememberChoice"`
	// Which terminal type the account uses.
	TerminalType *TerminalType `json:"terminalType"`
	// The broker's web-terminal URL the account last used for a web session (a prefill cache). nil for mobile
	// accounts.
	WebTerminalURL *string `json:"webTerminalUrl"`
	// The explicit WebSocket override that goes with WebTerminalURL, if any.
	WebEndpoint *string `json:"webEndpoint"`
	// Always present on API v1.41.0+. nil = nothing is wrong. An ISO-8601 UTC time = the broker refused the
	// account's remembered password at that time and TickerAll stopped reconnecting it. Fix it with one
	// [SessionsService.Start] carrying the current password; the field is nil again on the next read.
	CredentialRejectedAt *string `json:"credentialRejectedAt"`
	// When the account last became connected (ISO-8601 UTC); nil if it never has.
	LastHotAt *string `json:"lastHotAt"`
	// When the account was added (ISO-8601 UTC).
	CreatedAt string `json:"createdAt"`
}

// RememberChoiceResult is the result of [AccountsService.RememberPassword].
type RememberChoiceResult struct {
	// The account's id.
	ID string `json:"id"`
	// The choice now in force.
	RememberChoice RememberChoice `json:"rememberChoice"`
	// Whether this account is remembered once both settings are applied.
	Effective bool `json:"effective"`
	// A password is stored, encrypted, right now. For on it is captured on the account's next connect, never
	// by this call.
	Stored bool `json:"stored"`
	// 1 when the deletion of the password is not confirmed yet; call again.
	PendingPurge int64 `json:"pendingPurge"`
}

// AccountRemoval is the result of [AccountsService.Remove].
type AccountRemoval struct {
	// The removed account's id.
	ID string `json:"id"`
	// The account's status after removal: always DISCONNECTED.
	Status string `json:"status"`
	// True once the account has been removed from your roster.
	Removed bool `json:"removed"`
	// Whether a linked account was actually removed by THIS call (true), or nothing was linked under that id:
	// a typo, or already removed (false). The call is idempotent either way (always 200 with removed: true).
	Existed *bool `json:"existed"`
	// Your billable always-hot connection count after the removal.
	BillableCount int64 `json:"billableCount"`
}

// AccountAliasResult is the result of [AccountsService.SetAlias].
type AccountAliasResult struct {
	// The account's id.
	ID string `json:"id"`
	// The alias now in force; nil when cleared.
	Alias *string `json:"alias"`
}

// AccountDisconnect is the result of [AccountsService.Disconnect].
type AccountDisconnect struct {
	// The disconnected account's id.
	AccountID string `json:"accountId"`
	// The account's status after the call: disconnected. The account stays in your roster (cold) and re-warms
	// on the next [AccountsService.Reconnect].
	Status string `json:"status"`
	// Live broker-session hotness after the call: always false.
	Hot bool `json:"hot"`
}

// CentInfo tells how to convert a cent account's money fields.
type CentInfo struct {
	// The whole currency, e.g. USD.
	BaseCurrency string `json:"baseCurrency"`
	// Divide money fields by this to get BaseCurrency.
	UnitsPerBase float64 `json:"unitsPerBase"`
}

// AccountInfo is the live figures of an account.
type AccountInfo struct {
	// The broker's account display name.
	Name string `json:"name"`
	// The account type.
	AccountType string `json:"accountType"`
	// The broker's own account group (e.g. "demo\\Standard", "real\\Raw Spread"): the best account-type
	// signal the broker exposes. Present from the first read (known at login); nil when the broker did not
	// send one.
	Group *string `json:"group"`
	// Broker server-local minus UTC (seconds) for this account's trade/ledger records, measured from the
	// broker's own records. nil until known.
	ServerTimeOffsetSeconds *int64 `json:"serverTimeOffsetSeconds"`
	// Leverage, e.g. 500 for 1:500.
	Leverage float64 `json:"leverage"`
	// Balance.
	Balance float64 `json:"balance"`
	// The broker company.
	BrokerName *string `json:"brokerName"`
	// The broker's website.
	BrokerWebsite *string `json:"brokerWebsite"`
	// The broker's support address.
	SupportEmail *string `json:"supportEmail"`
	// The MetaQuotes ID.
	MetaQuotesID *string `json:"metaQuotesId"`
	// Account currency (e.g. "USD").
	Currency *string `json:"currency"`
	// Balance + floating P/L of open positions. nil on an MT4 account while it cannot be computed: an open
	// position has no price yet, or its profit cannot be converted to the account currency. The same on a
	// read-only and a trading login. Never a misleading 0.
	Equity *float64 `json:"equity"`
	// Margin currently used by open positions; 0 when flat. nil on an MT4 account when it cannot be computed.
	Margin *float64 `json:"margin"`
	// Equity minus used margin. nil whenever Equity or Margin is.
	FreeMargin *float64 `json:"freeMargin"`
	// equity / margin * 100; nil when no margin is in use, or when Equity is nil.
	MarginLevel *float64 `json:"marginLevel"`
	// Broker credit / deposit bonus in the account currency; nil when not reported.
	Credit *float64 `json:"credit"`
	// Cent account: the broker reports the deposit currency as a cent code (currency: "USC" = US cents) and
	// every money field is in that unit. true comes with Cent; false = a whole-currency account; nil =
	// deposit currency not known yet.
	IsCent *bool `json:"isCent"`
	// Present when IsCent is true: divide money fields by UnitsPerBase to get BaseCurrency.
	Cent *CentInfo `json:"cent"`
}

// AccountDetailOnline is an account whose live figures were read.
type AccountDetailOnline struct {
	// The account's id.
	ID string `json:"id"`
	// The platform.
	Broker BrokerName `json:"broker"`
	// The broker's server name.
	Server string `json:"server"`
	// The broker login.
	AccountNumber string `json:"accountNumber"`
	// Whether it is a demo account.
	IsDemo bool `json:"isDemo"`
	// true = the broker login is read-only, see AccountListing.ReadOnly; nil = not known.
	ReadOnly *bool `json:"readOnly"`
	// The margin model; nil = not known, see AccountListing.MarginMode.
	MarginMode *MarginMode `json:"marginMode"`
	// The broker's account display name, cached per account; nil until seen. Also in Account.Name. Set a
	// custom alias to override it in your UI.
	Name *string `json:"name"`
	// Your own custom alias for this account ([AccountsService.SetAlias]); nil when unset.
	Alias *string `json:"alias"`
	// Always present on API v1.41.0+. nil = nothing is wrong. An ISO-8601 UTC time = the broker refused the
	// account's remembered password at that time and TickerAll stopped reconnecting it. Fix it with one
	// [SessionsService.Start] carrying the current password; the field is nil again on the next read.
	CredentialRejectedAt *string `json:"credentialRejectedAt"`
	// Always online.
	Status AccountLiveStatus `json:"status"`
	// The live figures.
	Account *AccountInfo `json:"account"`
	// The open positions.
	Positions []Position `json:"positions"`
	// Pending/working orders inline: the full list, capped at 3000 rows. OrdersCount is the true total;
	// OrdersTruncated is true when it exceeds the cap, pointing to the canonical, uncapped
	// [OrdersService.ListPending]. Named Orders (never mixed into Positions), matching that dedicated
	// endpoint.
	Orders []PendingOrder `json:"orders"`
	// The true number of pending orders.
	OrdersCount int64 `json:"ordersCount"`
	// Whether Orders was cut at the cap.
	OrdersTruncated bool `json:"ordersTruncated"`
}

// AccountDetailOffline is an account that is not connected.
type AccountDetailOffline struct {
	// The account's id.
	ID string `json:"id"`
	// The platform.
	Broker BrokerName `json:"broker"`
	// The broker's server name.
	Server string `json:"server"`
	// The broker login.
	AccountNumber string `json:"accountNumber"`
	// Whether it is a demo account.
	IsDemo bool `json:"isDemo"`
	// true = the broker login is read-only, see AccountListing.ReadOnly; nil = not known.
	ReadOnly *bool `json:"readOnly"`
	// The margin model; nil = not known, see AccountListing.MarginMode.
	MarginMode *MarginMode `json:"marginMode"`
	// The broker's account display name, cached per account; nil until seen.
	Name *string `json:"name"`
	// Your own custom alias for this account ([AccountsService.SetAlias]); nil when unset.
	Alias *string `json:"alias"`
	// Same field as AccountDetailOnline.CredentialRejectedAt. When set, the account's data calls answer 409
	// BROKER_ACCOUNT_NOT_HOT with APIError.Reason CREDENTIAL_REJECTED.
	CredentialRejectedAt *string `json:"credentialRejectedAt"`
	// Always offline.
	Status AccountLiveStatus `json:"status"`
	// What to do about it.
	Hint string `json:"hint"`
}

// SymbolsResponse is the answer of the symbols endpoint.
type SymbolsResponse struct {
	// Broker-native symbol names.
	Symbols []string `json:"symbols"`
}

// TickValueCurrency is the deposit currency a SymbolSpec.TickValueAccount is expressed in.
type TickValueCurrency struct {
	// The currency code.
	Code string `json:"code"`
	// Where the figure comes from: wire = read off the broker; the others are derived.
	Source TickValueSource `json:"source"`
}

// SymbolSpec is the per-symbol volume constraints for validating an order size before placing.
type SymbolSpec struct {
	// The broker-native symbol name.
	Name string `json:"name"`
	// The smallest volume.
	VolumeMin float64 `json:"volumeMin"`
	// The largest volume.
	VolumeMax float64 `json:"volumeMax"`
	// The volume increment.
	VolumeStep float64 `json:"volumeStep"`
	// broker when the broker pushed all three volume fields (authoritative), else derived
	// (estimated by TickerAll, so best-effort, not authoritative) or default (MT4: a placeholder).
	//
	// Never broker on MT4 (MT4 brokers send no volume limits): derived, or default, a
	// placeholder 0.01 / 0.01 / 100; validate leniently, the broker decides at order time.
	SpecSource SpecSource `json:"specSource"`
	// MT5's ENUM_SYMBOL_TRADE_MODE when available: 0 = disabled, 1 = long only, 2 = short only, 3 = close
	// only, 4 = full. nil on MT4 (no equivalent) and on truncated or older responses.
	TradeMode *int64 `json:"tradeMode"`
	// Where TradeMode comes from, with the meaning SpecSource has for the volumes.
	TradeModeSource *SpecSource `json:"tradeModeSource"`
	// The pending-order lifetimes the broker accepts on this symbol, in the values TimeType takes on
	// [OrdersService.Place]: any of GTC, DAY, GTD.
	//
	// Check it before sending a DAY or GTD order instead of learning from a 422 INVALID_EXPIRATION. nil = not
	// known (every MT4 symbol, or a symbol whose broker did not say):
	// it is never a guessed list. An empty list is a real answer: none of the three.
	AllowedTimeTypes []TimeType `json:"allowedTimeTypes,omitzero"`
	// Decimal digits in price quotes.
	Digits *int64 `json:"digits"`
	// Smallest price unit (= 10^-digits).
	Point *float64 `json:"point"`
	// Smallest price increment: mirror of Point, named for risk math.
	TickSize *float64 `json:"tickSize"`
	// The least distance, in points, between the market price and a stop-loss, a take-profit or a pending order.
	// 0 = no limit; nil = not known.
	StopLevel *float64 `json:"stopLevel"`
	// The distance from the market price, in points, inside which the broker refuses to change or cancel an order.
	// 0 = no limit; nil = not known.
	FreezeLevel *float64 `json:"freezeLevel"`
	// Units of base currency per 1.00 lot.
	ContractSize *float64 `json:"contractSize"`
	// Profit-currency value of a one-point move on a 1.00-lot position (= contract size × point). Compute
	// risk/exposure as |entry - stop| / TickSize × TickValue × lots. nil when the broker record did not
	// yield a positive value.
	TickValue *float64 `json:"tickValue"`
	// Account/deposit-currency value of a one-point move on a 1.00-lot position: TickValue converted via the
	// deposit cross-rate. nil when the deposit currency or cross-rate is unavailable. DO NOT default this:
	// absent means "unknown", not ContractSize × TickSize (the profit-currency figure, wrong for any symbol
	// whose profit currency is not the account currency).
	TickValueAccount *float64 `json:"tickValueAccount"`
	// Deposit currency TickValueAccount is expressed in, and where it comes from.
	TickValueCurrency *TickValueCurrency `json:"tickValueCurrency"`
	// ISO code of the instrument currency, e.g. "EUR". nil when the broker record did not yield it.
	BaseCurrency *string `json:"baseCurrency"`
	// ISO code of the currency P&L accrues in.
	ProfitCurrency *string `json:"profitCurrency"`
	// ISO code of the currency the position margin is held in.
	MarginCurrency *string `json:"marginCurrency"`
}

// SymbolSpecsResponse is the answer of the symbol-specs endpoint.
type SymbolSpecsResponse struct {
	// One spec per symbol.
	Specs []SymbolSpec `json:"specs"`
}

// AccountDetail is one account ([AccountsService.Get]): with its live figures, or offline. Exactly one of the two is
// not nil:
//
//	if detail.Online == nil {
//		return fmt.Errorf("offline: %s", detail.Offline.Hint)
//	}
//	fmt.Println(detail.Online.Positions)
type AccountDetail struct {
	// Connected: live figures, positions and pending orders.
	Online *AccountDetailOnline
	// Not connected.
	Offline *AccountDetailOffline
}

func (d *AccountDetail) read(value any) bool {
	fields, ok := value.(map[string]any)
	if !ok {
		return false
	}
	// The status decides; when it is missing or new, what is there does.
	var online bool
	switch AccountLiveStatus(textField(value, "status")) {
	case AccountLiveStatusOnline:
		online = true
	case AccountLiveStatusOffline:
	default:
		for _, name := range [...]string{"account", "positions", "orders"} {
			_, there := fields[name]
			online = online || there
		}
	}
	if online {
		d.Online = new(AccountDetailOnline)
		readFields(reflect.ValueOf(d.Online).Elem(), fields)
	} else {
		d.Offline = new(AccountDetailOffline)
		readFields(reflect.ValueOf(d.Offline).Elem(), fields)
	}
	return true
}

// MarshalJSON writes the account the way the API does.
func (d AccountDetail) MarshalJSON() ([]byte, error) {
	if d.Online != nil {
		return json.Marshal(d.Online)
	}
	return json.Marshal(d.Offline)
}

// UnmarshalJSON reads what [AccountDetail.MarshalJSON] wrote. A null leaves d as it is, as encoding/json has it.
func (d *AccountDetail) UnmarshalJSON(data []byte) error {
	if string(bytes.TrimSpace(data)) == "null" {
		return nil
	}
	*d = AccountDetail{}
	return unmarshal(data, d)
}
