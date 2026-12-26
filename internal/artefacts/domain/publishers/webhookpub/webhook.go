// Package webhookpub declares the outbound port posting notifications to user webhooks.
package webhookpub

import "context"

// Sender posts a JSON body to an https URL already checked against the allowlist.
// Implementations refuse private, loopback and link-local destinations, never follow
// redirects and treat any non-2xx answer as an error.
type Sender interface {
	Send(ctx context.Context, url string, body []byte) error
}
