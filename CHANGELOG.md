# Changelog

## 0.19.1

Source compatible with 0.19.0: nothing was removed or changed in the API, only added.

**Direct routing**

- A direct endpoint that stops answering is left at once, and calls go to the base URL. Before, every call of its accounts failed until its short-lived token was renewed, up to an hour. A trade whose answer was lost there is still not sent again.
- An account that the endpoint no longer has uses the base URL; the others stay direct.
- An account connected after the first call is found too, and so is one whose login changed.
- `Stream.Connect` goes on at the base URL when the direct endpoint does not open, and an open stream moves there by itself when you subscribe to an account its endpoint does not serve or refuses. A move is a `StreamCloseEvent` with code 1000, a `StreamReconnectEvent` and a `StreamOpenEvent`.
- A computer whose clock is fast no longer looks the endpoint up before every call.
- The lookup takes at most half of the time that the context of the call leaves, not only of the timeout.

**Sessions**

- `Accounts.Reconnect` and `Sessions.Reconnect` return the account's id, status, expiry, server and login. Before, all of them were empty. Whether it is a demo account is not in the answer: the new field `IsDemoKnown` is then `false`.
- A kept session is re-armed with the password or token that worked last.
- A password that the account did not take (`Sessions.Start` returns `PasswordUpdateKept`, for example for a read-only one) replaces no login the SDK holds. Direct routing could later log the account in with it.
- `Sessions.RearmPending` returns the accounts it re-armed. Before, one whose login had failed was in the list too.
- `Accounts.Remove` and `Accounts.Disconnect` drop the login the SDK holds. Before, a later call could connect the account again, and it was billed again.

**Trades**

- A trade that was accepted with an answer that is empty or unreadable now has the `Outcome` `unknown`, and its message says to check the account. It is never sent again, not even with `WithQueueIfReconnecting`.
- The error examples name everything that may have run before any refusal.

**Stream**

- After an outage an account is subscribed again as soon as its own login has ended. Before, one slow login held up all the others.
- The pauses between attempts start again at 1 s only once something was received, so a server that closes each connection at once is not flooded.
- `WaitForTick` with an `AccountID` waits for a tick of that account. Before, a tick of any other account answered it. It never returns a tick from before an outage.
- `UnsubscribeTicks` also forgets the last tick; `LatestTick` returns the newest of the accounts that are left.
- `Events` with a context that has ended no longer takes the events that were waiting for the first reader.
- `Stream.Close` and `Client.Close` could hang for as long as the connection lasted, when it stalled in the middle of a message at that moment. They take a few seconds at most, as documented.
- With `GODEBUG=asynctimerchan=1`, which Go has until 1.26, a new stream could take a server for silent.

**Other**

- New fields: `ReadOnly` and `MarginMode` on accounts, `StopLevel` and `FreezeLevel` on symbol specs, `OldSessionDropped` and the status `persisted-cold` on a migration.
- The error of a call that its context stopped also wraps the cause given to `context.WithCancelCause`.
- `AsSeat` refuses an id that is not printable ASCII. Such an id did not reach the server as it was written, and another seat was made.
- `WithBaseURL` refuses a query or a fragment, which made every request wrong, and takes `HTTPS://` for the stream too.
- A number in `SystemEvent.Data` that no `float64` can hold is a `json.Number`; before, the event could not be encoded again.
- An `AccountDetail` that is not set can be encoded and decoded.
- A connection that was being made while the client was closed is closed too.
- After `Client.Close` no call that waits in the queue is sent any more. The next one could still go out when closing ended the call before it.

## 0.19.0

First release. Covers the same API as version 0.19.0 of the TypeScript and Python SDKs.
