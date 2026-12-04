package host

import (
	"net/http"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/tlspolicy"
)

// ThirdPartyHTTPClient returns an HTTP client for a third-party service whose TLS settings follow the third-party policy.
func ThirdPartyHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, Transport: tlspolicy.ThirdPartyTransport()}
}
