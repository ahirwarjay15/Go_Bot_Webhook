//go:build integration

package services

import "net/http"

// SubstituteProvider replaces network access only in the serial integration suite.
func SubstituteProvider(transport http.RoundTripper) func() {
	old := providerClient
	providerClient = &http.Client{Transport: transport}
	return func() { providerClient = old }
}
