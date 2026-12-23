package tickerall

import "context"

// OutboundWebhooksService manages your outbound webhooks.
//
// TickerAll POSTs every trade change on your accounts (market and pending orders, closes, stop-loss /
// take-profit changes, cancellations, pending fills) to your own https:// URL, signed with HMAC-SHA256 when a
// secret is set. Covers trades placed through TickerAll and in the MT5 app or an EA. A Pro / Enterprise
// feature.
type OutboundWebhooksService struct{ core *core }

// Create registers a webhook. Accounts / events empty or left out = all of them.
func (s *OutboundWebhooksService) Create(ctx context.Context, input OutboundWebhookCreateInput, opts ...CallOption) (*OutboundWebhook, error) {
	return call[OutboundWebhook](ctx, s.core, post("/v1/outbound-webhooks").json(input), opts)
}

// List lists your webhooks, plus every event name you can subscribe to.
func (s *OutboundWebhooksService) List(ctx context.Context, opts ...CallOption) (*OutboundWebhooksResponse, error) {
	return call[OutboundWebhooksResponse](ctx, s.core, get("/v1/outbound-webhooks"), opts)
}

// Update changes any field; set only what changes. A null WebhookSecret stops signing.
func (s *OutboundWebhooksService) Update(ctx context.Context, webhookID string, input OutboundWebhookUpdateInput, opts ...CallOption) (*OutboundWebhook, error) {
	req := patch("/v1/outbound-webhooks/{}", webhookID).json(input)
	return call[OutboundWebhook](ctx, s.core, req, opts)
}

// Delete deletes a webhook; nothing more is sent to its URL.
func (s *OutboundWebhooksService) Delete(ctx context.Context, webhookID string, opts ...CallOption) (*OutboundWebhookDeletion, error) {
	return call[OutboundWebhookDeletion](ctx, s.core, del("/v1/outbound-webhooks/{}", webhookID), opts)
}
