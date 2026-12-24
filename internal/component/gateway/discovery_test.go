/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package gateway

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	. "github.com/onsi/gomega"
)

func discoveryServer(t *testing.T, status int, body string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != discoveryPath {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server
}

func discoveryDoc(issuer string) string {
	return `{"issuer": "` + issuer + `"}`
}

// A working OIDC provider passes: reachable discovery document whose
// advertised issuer matches.
func TestCheckIssuerDiscoveryOK(t *testing.T) {
	g := NewWithT(t)

	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != discoveryPath {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(discoveryDoc(server.URL)))
	}))
	t.Cleanup(server.Close)

	err := CheckIssuerDiscovery(context.Background(), server.URL, nil)
	g.Expect(err).NotTo(HaveOccurred())
}

// The story's case: an issuer URL that passes CR validation but serves no
// OIDC discovery must fail the probe — Authorino only logs this and reports
// the AuthConfig Ready=True, so the operator must surface it.
func TestCheckIssuerDiscoveryMissingDocument(t *testing.T) {
	g := NewWithT(t)

	server := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(server.Close)

	err := CheckIssuerDiscovery(context.Background(), server.URL, nil)
	g.Expect(err).To(HaveOccurred())
	g.Expect(err.Error()).To(ContainSubstring("HTTP 404"))
}

// A discovery document advertising a different issuer fails: tokens would
// carry a mismatched iss.
func TestCheckIssuerDiscoveryIssuerMismatch(t *testing.T) {
	g := NewWithT(t)

	server := discoveryServer(t, http.StatusOK, discoveryDoc("https://other.example.com"))
	err := CheckIssuerDiscovery(context.Background(), server.URL, nil)
	g.Expect(err).To(HaveOccurred())
	g.Expect(err.Error()).To(ContainSubstring("advertises issuer"))
}

func TestCheckIssuerDiscoveryMalformedDocument(t *testing.T) {
	g := NewWithT(t)

	server := discoveryServer(t, http.StatusOK, "not json")
	err := CheckIssuerDiscovery(context.Background(), server.URL, nil)
	g.Expect(err).To(HaveOccurred())
	g.Expect(err.Error()).To(ContainSubstring("not valid JSON"))
}

func TestCheckIssuerDiscoveryUnreachable(t *testing.T) {
	g := NewWithT(t)

	server := httptest.NewServer(http.NotFoundHandler())
	url := server.URL
	server.Close()

	err := CheckIssuerDiscovery(context.Background(), url, nil)
	g.Expect(err).To(HaveOccurred())
	g.Expect(err.Error()).To(ContainSubstring("OIDC discovery for issuer"))
}
