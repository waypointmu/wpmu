// SPDX-License-Identifier: GPL-3.0-or-later

package client

import (
	"errors"
	"net/http"
)

// offlineTransport refuses every request at once: the package manager asks the network for trust
// roots and indexes while it installs, which made tests wait for a real host (seconds, and flaky).
type offlineTransport struct{}

func (offlineTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("offline in tests")
}

// offlineHTTP is an HTTP client for Config.HTTP that never leaves the machine.
func offlineHTTP() *http.Client { return &http.Client{Transport: offlineTransport{}} }
