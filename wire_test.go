package main

import (
	abi "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	wire "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi/v2"
	api "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
	"testing"
)

// Check the SDK's binary field projection, in particular the dynamic metadata
// string and credential-only scope. A dropped scope would reject the whole request.
func TestAfterAuthWireScope(t *testing.T) {
	l := newLimiter(1)
	l.acquire("held", "alpha")
	key, _ := wire.Lookup(wire.Plugin, abi.MethodRequestInterceptAfter)
	frame, err := wire.Encode(key, wire.Request, api.RequestInterceptRequest{RequestID: "next", Metadata: map[string]any{"selected_auth_id": "alpha", "stream": true}})
	if err != nil {
		t.Fatal(err)
	}
	reply, err := wire.Handle(frame, nil, l.dispatch)
	if err != nil {
		t.Fatal(err)
	}
	var resp api.RequestInterceptResponse
	if err := wire.Decode(reply, &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.Terminate || resp.TerminateScope != "credential" || resp.StatusCode != 429 || resp.ResponseHeaders.Get("Retry-After") != "1" {
		t.Fatalf("unexpected busy response %+v", resp)
	}
}
