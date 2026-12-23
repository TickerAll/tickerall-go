package tickerall

import "context"

// CopyService is copy trading.
//
// Mirror one MASTER account's trades to many FOLLOWER accounts, each scaled / symbol-mapped / risk-clamped to
// its own size. Create a set, tune each follower, arm it, and the moment the master trades the followers
// follow. All accounts are your own (self-copy). A Pro / Enterprise feature.
type CopyService struct{ core *core }

// CreateSet creates a copy set (a master account + optional followers).
func (s *CopyService) CreateSet(ctx context.Context, input CopyCreateSetInput, opts ...CallOption) (*CopySet, error) {
	return call[CopySet](ctx, s.core, post("/v1/copy/sets").json(input), opts)
}

// ListSets lists your copy sets (each with a follower count).
func (s *CopyService) ListSets(ctx context.Context, opts ...CallOption) (*CopySetsResponse, error) {
	return call[CopySetsResponse](ctx, s.core, get("/v1/copy/sets"), opts)
}

// GetSet returns one copy set with its followers.
func (s *CopyService) GetSet(ctx context.Context, setID string, opts ...CallOption) (*CopySet, error) {
	return call[CopySet](ctx, s.core, get("/v1/copy/sets/{}", setID), opts)
}

// UpdateSet updates a set: rename, change the failure policy, arm/pause (Enabled), or set the delivery webhook URL and
// secret.
func (s *CopyService) UpdateSet(ctx context.Context, setID string, input CopyUpdateSetInput, opts ...CallOption) (*CopySet, error) {
	return call[CopySet](ctx, s.core, patch("/v1/copy/sets/{}", setID).json(input), opts)
}

// Arm arms a set: it starts mirroring the master's trades.
func (s *CopyService) Arm(ctx context.Context, setID string, opts ...CallOption) (*CopySet, error) {
	return s.UpdateSet(ctx, setID, CopyUpdateSetInput{Enabled: new(true)}, opts...)
}

// Pause pauses a set: it stops mirroring (existing follower positions are left as they are).
func (s *CopyService) Pause(ctx context.Context, setID string, opts ...CallOption) (*CopySet, error) {
	return s.UpdateSet(ctx, setID, CopyUpdateSetInput{Enabled: new(false)}, opts...)
}

// DeleteSet deletes a set (and removes its followers, position map and log).
func (s *CopyService) DeleteSet(ctx context.Context, setID string, opts ...CallOption) error {
	_, err := s.core.plain(ctx, del("/v1/copy/sets/{}", setID), opts)
	return err
}

// AddFollower adds a follower to a set.
func (s *CopyService) AddFollower(ctx context.Context, setID string, input CopyFollowerInput, opts ...CallOption) (*CopyFollower, error) {
	return call[CopyFollower](ctx, s.core, post("/v1/copy/sets/{}/followers", setID).json(input), opts)
}

// UpdateFollower updates a follower's config (only the fields you set change).
func (s *CopyService) UpdateFollower(ctx context.Context, setID, followerID string, input CopyFollowerConfig, opts ...CallOption) (*CopyFollower, error) {
	req := patch("/v1/copy/sets/{}/followers/{}", setID, followerID).json(input)
	return call[CopyFollower](ctx, s.core, req, opts)
}

// RemoveFollower removes a follower from a set.
func (s *CopyService) RemoveFollower(ctx context.Context, setID, followerID string, opts ...CallOption) error {
	_, err := s.core.plain(ctx, del("/v1/copy/sets/{}/followers/{}", setID, followerID), opts)
	return err
}

// GetStats returns the dashboard stats for a set: totals, replication rate, and per-follower rollups.
func (s *CopyService) GetStats(ctx context.Context, setID string, opts ...CallOption) (*CopyStats, error) {
	return call[CopyStats](ctx, s.core, get("/v1/copy/sets/{}/stats", setID), opts)
}

// GetLog returns the copy log for a set: every mirrored action + its outcome, newest first. Page with Before (an ISO
// timestamp) + Limit (default 50, max 200).
func (s *CopyService) GetLog(ctx context.Context, setID string, options CopyLogOptions, opts ...CallOption) (*CopyLogPage, error) {
	req := get("/v1/copy/sets/{}/log", setID).addInt("limit", options.Limit).addText("before", options.Before)
	return call[CopyLogPage](ctx, s.core, req, opts)
}
