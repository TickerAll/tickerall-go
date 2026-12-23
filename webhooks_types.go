package tickerall

// OutboundWebhookEvent is a trade event that an outbound webhook can receive.
type OutboundWebhookEvent string

// The known values of [OutboundWebhookEvent].
const (
	// A position opened.
	OutboundWebhookEventPositionOpened OutboundWebhookEvent = "position.opened"
	// A position closed, in full or in part.
	OutboundWebhookEventPositionClosed OutboundWebhookEvent = "position.closed"
	// A position's levels changed.
	OutboundWebhookEventPositionModified OutboundWebhookEvent = "position.modified"
	// A pending order was placed.
	OutboundWebhookEventOrderPlaced OutboundWebhookEvent = "order.placed"
	// A pending order changed.
	OutboundWebhookEventOrderModified OutboundWebhookEvent = "order.modified"
	// A pending order was cancelled.
	OutboundWebhookEventOrderCancelled OutboundWebhookEvent = "order.cancelled"
	// A pending order filled.
	OutboundWebhookEventOrderFilled OutboundWebhookEvent = "order.filled"
)

// MachineWebhookEvent is the dedicated machine's events (Infrastructure add-on), sent only to a webhook that
// lists them.
type MachineWebhookEvent string

// The known values of [MachineWebhookEvent].
const (
	// The machine stopped answering its health check.
	MachineWebhookEventUnreachable MachineWebhookEvent = "machine.unreachable"
	// The machine answers its health check again.
	MachineWebhookEventReachable MachineWebhookEvent = "machine.reachable"
)

// WebhookEvent is any event a webhook can list: a trade event or a machine event. An [OutboundWebhookEvent],
// a [MachineWebhookEvent] or its text converts into it.
type WebhookEvent string

// The known values of [WebhookEvent].
const (
	// A position opened.
	WebhookEventPositionOpened WebhookEvent = "position.opened"
	// A position closed, in full or in part.
	WebhookEventPositionClosed WebhookEvent = "position.closed"
	// A position's levels changed.
	WebhookEventPositionModified WebhookEvent = "position.modified"
	// A pending order was placed.
	WebhookEventOrderPlaced WebhookEvent = "order.placed"
	// A pending order changed.
	WebhookEventOrderModified WebhookEvent = "order.modified"
	// A pending order was cancelled.
	WebhookEventOrderCancelled WebhookEvent = "order.cancelled"
	// A pending order filled.
	WebhookEventOrderFilled WebhookEvent = "order.filled"
	// The dedicated machine stopped answering its health check.
	WebhookEventMachineUnreachable WebhookEvent = "machine.unreachable"
	// The dedicated machine answers its health check again.
	WebhookEventMachineReachable WebhookEvent = "machine.reachable"
)

// OutboundWebhookCreateInput is a webhook to create ([OutboundWebhooksService.Create]).
type OutboundWebhookCreateInput struct {
	// A name for it.
	Name string `json:"name"`
	// A public https:// URL.
	URL string `json:"url"`
	// Whether it delivers.
	Enabled *bool `json:"enabled,omitzero"`
	// The accounts it covers; empty = every account you have, including ones added later.
	AccountIDs []string `json:"accountIds,omitzero"`
	// The events it receives; empty = every trade event.
	Events []WebhookEvent `json:"events,omitzero"`
	// HMAC-SHA256 signing key (16+ chars) for X-Tickerall-Signature. Write-only.
	WebhookSecret Patch[Secret] `json:"webhookSecret,omitzero"`
}

// OutboundWebhookUpdateInput holds the changes to a webhook ([OutboundWebhooksService.Update]). Only the
// fields you set change.
type OutboundWebhookUpdateInput struct {
	// Its name.
	Name *string `json:"name,omitzero"`
	// A public https:// URL.
	URL *string `json:"url,omitzero"`
	// Whether it delivers.
	Enabled *bool `json:"enabled,omitzero"`
	// The accounts it covers; empty = every account you have, including ones added later.
	AccountIDs []string `json:"accountIds,omitzero"`
	// The events it receives; empty = every trade event.
	Events []WebhookEvent `json:"events,omitzero"`
	// A new signing key, or null to stop signing.
	WebhookSecret Patch[Secret] `json:"webhookSecret,omitzero"`
}

// OutboundWebhook is an outbound webhook.
type OutboundWebhook struct {
	// The webhook's id.
	ID string `json:"id"`
	// Its name.
	Name string `json:"name"`
	// Where it delivers.
	URL string `json:"url"`
	// Whether a signing secret is set (the secret itself is never returned).
	HasWebhookSecret bool `json:"hasWebhookSecret"`
	// Empty = every account you have, including ones added later.
	AccountIDs []string `json:"accountIds"`
	// Empty = every trade event (machine events only when listed).
	Events []WebhookEvent `json:"events"`
	// Whether it delivers.
	Enabled bool `json:"enabled"`
	// When it was created (ISO-8601 UTC).
	CreatedAt string `json:"createdAt"`
	// When it last changed (ISO-8601 UTC).
	UpdatedAt string `json:"updatedAt"`
}

// OutboundWebhooksResponse is the answer of [OutboundWebhooksService.List].
type OutboundWebhooksResponse struct {
	// Your webhooks.
	Webhooks []OutboundWebhook `json:"webhooks"`
	// Every event name a webhook can list.
	Events []WebhookEvent `json:"events"`
}

// OutboundWebhookPayload is the JSON body of one delivery (the event name is also in the X-Tickerall-Event
// header).
type OutboundWebhookPayload struct {
	// What happened.
	Event OutboundWebhookEvent `json:"event"`
	// Unique per delivery.
	ID string `json:"id"`
	// The webhook's id.
	WebhookID string `json:"webhookId"`
	// The account's id.
	AccountID string `json:"accountId"`
	// Position ticket (position.*, order.filled) or order ticket (order.*).
	Ticket TicketText `json:"ticket"`
	// The symbol.
	Symbol string `json:"symbol"`
	// Buy or sell.
	Side *OrderSide `json:"side"`
	// position.opened / order.placed only.
	OrderType *OrderType `json:"orderType"`
	// Volume in lots.
	Volume *float64 `json:"volume"`
	// Fill price, or the pending order's price.
	Price *float64 `json:"price"`
	// nil = not set.
	StopLoss *float64 `json:"stopLoss"`
	// nil = not set.
	TakeProfit *float64 `json:"takeProfit"`
	// position.closed only.
	ClosedVolume *float64 `json:"closedVolume"`
	// position.closed only; 0 = fully closed.
	RemainingVolume *float64 `json:"remainingVolume"`
	// The comment.
	Comment *string `json:"comment"`
	// When it happened (ISO-8601 UTC).
	Ts string `json:"ts"`
}

// MachineWebhookPayload is the body of a machine event.
type MachineWebhookPayload struct {
	// What happened.
	Event MachineWebhookEvent `json:"event"`
	// The same for the same change.
	ID string `json:"id"`
	// The webhook's id.
	WebhookID string `json:"webhookId"`
	// The machine's id, from [Client.GetMachine].
	Machine string `json:"machine"`
	// Whether it answers.
	Reachable bool `json:"reachable"`
	// The time of the health check (ISO-8601 UTC).
	Ts string `json:"ts"`
}

// OutboundWebhookDeletion is the result of [OutboundWebhooksService.Delete].
type OutboundWebhookDeletion struct {
	// Always true.
	Deleted bool `json:"deleted"`
}

// UnmarshalJSON reads the body of a delivery. As every answer, it is read leniently: an unknown field or a missing one
// is no error.
func (p *OutboundWebhookPayload) UnmarshalJSON(data []byte) error {
	type payload OutboundWebhookPayload
	var read payload
	err := unmarshal(data, &read)
	*p = OutboundWebhookPayload(read)
	return err
}

// UnmarshalJSON reads the body of a delivery. As every answer, it is read leniently: an unknown field or a missing one
// is no error.
func (p *MachineWebhookPayload) UnmarshalJSON(data []byte) error {
	type payload MachineWebhookPayload
	var read payload
	err := unmarshal(data, &read)
	*p = MachineWebhookPayload(read)
	return err
}
