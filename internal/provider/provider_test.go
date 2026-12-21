// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

const testToken = "example-token"

// testAccProtoV6ProviderFactories are used to instantiate a provider during
// acceptance testing. The factory function will be invoked for every Terraform
// CLI command executed to create a provider server to which the CLI can
// reattach.
var testAccProtoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"custom": providerserver.NewProtocol6WithError(New("test")()),
}

// testEndpoint describes how the fake API responds for a REST endpoint.
type testEndpoint struct {
	responseKey string
	idAttribute string
}

// testEndpoints is populated by the generated resource tests.
var testEndpoints = map[string]testEndpoint{}

// testProviderConfig starts a fake API for the duration of the test and returns
// the provider configuration to use it, so that no real API is needed.
func testProviderConfig(t *testing.T) string {
	t.Helper()

	server := httptest.NewServer(newFakeAPI())
	t.Cleanup(server.Close)

	return fmt.Sprintf(`
provider "custom" {
  host  = %q
  token = %q
}
`, server.URL, testToken)
}

// newFakeAPI returns an in-memory API that stores whatever the provider sends.
func newFakeAPI() http.Handler {
	var mu sync.Mutex
	objects := map[string]map[string]any{}
	nextID := 1

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()

		if r.Header.Get("Authorization") != "Bearer "+testToken {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		// Match either the endpoint itself or an object below it.
		path, id := r.URL.Path, ""
		endpoint, ok := testEndpoints[path]
		if !ok {
			i := strings.LastIndex(path, "/")
			path, id = path[:i], path[i+1:]
			if endpoint, ok = testEndpoints[path]; !ok {
				http.NotFound(w, r)
				return
			}
		}

		var body map[string]any
		if r.Method == http.MethodPost || r.Method == http.MethodPut {
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		}

		if r.Method == http.MethodPost && id == "" {
			id = fmt.Sprintf("test-%d", nextID)
			nextID++
		} else if _, ok := objects[path+"/"+id]; !ok {
			http.NotFound(w, r)
			return
		}
		key := path + "/" + id

		var response any
		switch r.Method {
		case http.MethodPost, http.MethodPut:
			body[endpoint.idAttribute] = id
			objects[key] = body
			response = body
			if endpoint.responseKey != "" {
				response = map[string]any{endpoint.responseKey: body}
			}
		case http.MethodGet:
			response = objects[key]
		case http.MethodDelete:
			delete(objects, key)
			response = map[string]any{}
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(response); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
}
