package main

import "C"
import (
	"encoding/json"
	"errors"
	"net/http"
	"unsafe"

	abi "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	wire "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi/v2"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi/v2/native"
	api "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
	"gopkg.in/yaml.v3"
)

const defaultLimit = 3
const statsPath = "/slots/stats"
const version = "0.1.1"

// The host RPC projection uses lowercase keys, unlike the SDK's untagged Go struct.
type managementRegistration struct {
	Routes []api.ManagementRoute `json:"routes"`
}

type registration struct {
	Schema       uint32          `json:"schema_version"`
	Metadata     api.Metadata    `json:"metadata"`
	Capabilities map[string]bool `json:"capabilities"`
}

func configure(raw []byte) (int, error) {
	cfg := struct {
		Limit int `yaml:"max_concurrency"`
	}{Limit: defaultLimit}
	if err := yaml.Unmarshal(raw, &cfg); err != nil || cfg.Limit < 1 {
		return 0, errors.New("max_concurrency must be a positive integer")
	}
	return cfg.Limit, nil
}

func (l *limiter) register(call *wire.Call) (registration, error) {
	var p struct {
		Config []byte `json:"config_yaml"`
		Schema uint32 `json:"schema_version"`
	}
	if err := call.Decode(&p); err != nil {
		return registration{}, err
	}
	if p.Schema < abi.SchemaVersion {
		return registration{}, errors.New("CPA schema 16 or later required")
	}
	n, err := configure(p.Config)
	if err != nil {
		return registration{}, err
	}
	l.resize(n)
	return registration{Schema: abi.SchemaVersion, Metadata: api.Metadata{
		Name: "Credential Slots · 单账号并发", Version: version, Author: "Eazed-Yu",
		GitHubRepository: "https://github.com/Eazed-Yu/cpa-plugin-slots",
		ConfigFields:     []api.ConfigField{{Name: "max_concurrency", Type: api.ConfigFieldTypeInteger, Default: defaultLimit, Description: "每个凭证同时允许的请求数，跨模型合计。满额时由 CPA 尝试其他凭证。"}},
	}, Capabilities: map[string]bool{
		"request_interceptor": true, "request_interceptor_omit_body_before": true, "request_interceptor_omit_body_after": true,
		"request_lifecycle_plugin": true, "management_api": true,
	}}, nil
}

func busy() api.RequestInterceptResponse {
	return api.RequestInterceptResponse{
		Terminate: true, TerminateScope: "credential", StatusCode: http.StatusTooManyRequests,
		ResponseHeaders: http.Header{"Content-Type": {"application/json"}, "Retry-After": {"1"}},
		ResponseBody:    []byte(`{"error":{"type":"rate_limit_error","code":"credential_busy","message":"Credential concurrency limit reached. Retry shortly."}}`),
	}
}

func (l *limiter) dispatch(call *wire.Call) (*wire.Result, error) {
	var data any
	switch call.Method() {
	case abi.MethodPluginRegister, abi.MethodPluginReconfigure:
		reg, err := l.register(call)
		if err != nil {
			return nil, err
		}
		data = reg
	case abi.MethodPluginQuiesce, abi.MethodPluginShutdown:
		data = struct{}{}
	case abi.MethodRequestInterceptBefore:
		data = api.RequestInterceptResponse{}
	case abi.MethodRequestInterceptAfter:
		var req struct {
			RequestID string
			Metadata  map[string]any
		}
		if err := call.Decode(&req); err != nil {
			return nil, err
		}
		id, _ := req.Metadata["selected_auth_id"].(string)
		if l.acquire(req.RequestID, id) {
			data = api.RequestInterceptResponse{}
		} else {
			data = busy()
		}
	case abi.MethodRequestComplete:
		var event struct{ RequestID string }
		if err := call.Decode(&event); err != nil {
			return nil, err
		}
		l.release(event.RequestID)
		data = struct{}{}
	case abi.MethodManagementRegister:
		data = managementRegistration{Routes: []api.ManagementRoute{{Method: "GET", Path: statsPath}}}
	case abi.MethodManagementHandle:
		body, err := json.Marshal(l.stats())
		if err != nil {
			return nil, err
		}
		data = api.ManagementResponse{StatusCode: 200, Headers: http.Header{"Content-Type": {"application/json"}, "Cache-Control": {"no-store"}}, Body: body}
	default:
		return nil, errors.New("unsupported method")
	}
	return &wire.Result{Data: data}, nil
}

//export cliproxy_plugin_init_v2
func cliproxy_plugin_init_v2(host, plugin unsafe.Pointer) C.int {
	l := newLimiter(defaultLimit)
	return C.int(native.Init(host, plugin, l.dispatch, nil))
}
func main() {}
