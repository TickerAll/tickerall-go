// Package tickerall is the official Go client for the TickerAll REST + WebSocket API: place trades, stream live
// market data and manage MetaTrader 4 and 5 broker sessions, without a terminal in the path.
//
// Make a [Client] with [New] and share it (a zero or nil Client, service or [Stream] is not usable). Its fields group the calls: [Client.Sessions] connects a broker account,
// [Client.Orders] and [Client.Positions] trade on it, [Client.Stream] streams it.
//
//	client, err := tickerall.New(os.Getenv("TICKERALL_API_KEY"))
//	…
//	order, err := client.Orders.Place(ctx, accountID, tickerall.PlaceOrderParams{
//		Type: "market", Symbol: "EURUSDm", Side: "BUY", Volume: 0.1, StopLoss: new(1.08),
//	})
//
// # Requests
//
// Every call takes a context, what it needs, and then options of the call itself: a [CallOption] such as
// [WithTimeout] for all of them, an [IdempotentOption] such as [WithIdempotencyKey] for those that change something.
//
// An optional field is a pointer: set it with new(1.08) and leave it out otherwise. A field that can also be
// cleared is a [Patch]. Text with a known set of values has a named type with constants, and plain text works in its
// place. Name the fields when you write a struct: later versions add some.
//
// # Answers
//
// Answers are read leniently, so that an addition on the server does not break a program that is already deployed.
// A field the server may leave out is a pointer, and nil means "not known", never 0. A value of a named text type
// that is newer than this package arrives as it is.
//
// # Errors
//
// An error answer, or a request that got no answer, is an [*APIError]. Its class is told with errors.Is: see
// [ErrServiceUnavailable] and its siblings. Arguments the package refuses, before anything is sent, give an
// [*ArgumentError], and the live stream a [*StreamError]. When the context of a call ends, errors.Is(err, ctx.Err())
// is true.
//
// After a timeout, a lost connection, a 5xx without an error of the API in it, a success that cannot be read, or a
// cancelled context, a trade may have been executed all the same. Do not send it again: look for it in the positions, the pending orders and the history,
// and if it is not there, look again later. Only an [APIError.Outcome] of not_sent allows the same request again.
//
// # Trades are sent once
//
// The package never sends a trade again by itself after it may have reached the broker, and it keeps net/http from
// doing so. [WithQueueIfReconnecting] opts a call into replays where the API can tell a repeat, and
// [SessionsService.KeepAlive] into one retry after a cold account was connected again.
//
// # Secrets
//
// Passwords, tokens and signing keys are of type [Secret], which prints as "[redacted]". No error, and nothing in
// this package that you print or log, shows one.
package tickerall
