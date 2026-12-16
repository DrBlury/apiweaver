package info

import (
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/drblury/apiweaver/probe"
	"github.com/drblury/apiweaver/responder"
)

// InfoProvider returns the payload that will be exposed by the version endpoint.
// The provider allows callers to inject their own source for build metadata or
// runtime diagnostics.
type InfoProvider func() any

// SwaggerProvider returns the raw OpenAPI document that should be rendered by
// the documentation endpoints. It is commonly backed by an embedded JSON file
// generated at build time.
type SwaggerProvider func() ([]byte, error)

// AsyncAPIProvider returns a JSON object for the AsyncAPI documentation
// endpoints. Convert YAML to JSON before returning the document.
type AsyncAPIProvider func() ([]byte, error)

// InfoOption follows the functional options pattern used by NewInfoHandler to
// configure optional collaborators such as the responder, base URL, and
// information providers.
type InfoOption func(*InfoHandler)

// TemplateDataProvider allows callers to customise the data payload passed to
// the OpenAPI HTML template at render time.
type TemplateDataProvider func(r *http.Request, baseURL string) any

// AsyncAPITemplateDataProvider allows callers to customise the data payload
// passed to the AsyncAPI HTML template at render time.
type AsyncAPITemplateDataProvider func(r *http.Request, baseURL string) any

const defaultProbeTimeout = 2 * time.Second

// ProbeFunc is executed to determine the outcome of liveness or readiness
// probes. Returning a non-nil error marks the probe as failed.
type ProbeFunc = probe.Func

// InfoHandler wires the generated OpenAPI handlers with auxiliary endpoints
// that expose build information, status checks, and a pre-built HTML UI.
type InfoHandler struct {
	*responder.Responder
	baseURL              string
	infoProvider         InfoProvider
	swaggerProvider      SwaggerProvider
	openapiTemplate      *template.Template
	dataProvider         TemplateDataProvider
	asyncapiProvider     AsyncAPIProvider
	asyncapiTemplate     *template.Template
	asyncapiDataProvider AsyncAPITemplateDataProvider
	hatchExplorer        bool
	hatchTrace           bool
	hatchAPIPort         int
	hatchDashboardPort   int
	probeTimeout         time.Duration
	livenessChecks       []ProbeFunc
	readinessChecks      []ProbeFunc
}

// NewInfoHandler constructs an InfoHandler with sensible defaults. Callers can
// supply InfoOption values to plug in domain specific providers or override the
// base responder implementation.
func NewInfoHandler(opts ...InfoOption) *InfoHandler {
	ih := &InfoHandler{
		Responder: responder.NewResponder(),
		infoProvider: func() any {
			return map[string]string{}
		},
		openapiTemplate:      defaultOpenAPITemplate,
		dataProvider:         defaultTemplateDataProvider,
		asyncapiTemplate:     defaultAsyncAPITemplate,
		asyncapiDataProvider: defaultTemplateDataProvider,
		probeTimeout:         defaultProbeTimeout,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(ih)
		}
	}
	return ih
}

// WithInfoResponder replaces the responder used to craft JSON responses and
// handle error reporting.
func WithInfoResponder(responder *responder.Responder) InfoOption {
	return func(ih *InfoHandler) {
		if responder != nil {
			ih.Responder = responder
		}
	}
}

// WithBaseURL sets the URL prefix that will be injected into the rendered
// documentation template. It does not change the routes installed by Register.
func WithBaseURL(baseURL string) InfoOption {
	return func(ih *InfoHandler) {
		ih.baseURL = strings.TrimRight(baseURL, "/")
	}
}

// WithInfoProvider swaps the default metadata provider with a user supplied
// implementation.
func WithInfoProvider(provider InfoProvider) InfoOption {
	return func(ih *InfoHandler) {
		if provider != nil {
			ih.infoProvider = provider
		}
	}
}

// WithSwaggerProvider sets the source of the OpenAPI JSON document that backs
// the documentation endpoints.
func WithSwaggerProvider(provider SwaggerProvider) InfoOption {
	return func(ih *InfoHandler) {
		if provider != nil {
			ih.swaggerProvider = provider
		}
	}
}

// WithOpenAPITemplate injects a custom html/template instance used to render
// the OpenAPI viewer page. Callers can parse templates from disk or embed them
// via go:embed before passing them in.
func WithOpenAPITemplate(tmpl *template.Template) InfoOption {
	return func(ih *InfoHandler) {
		if tmpl != nil {
			ih.openapiTemplate = tmpl
		}
	}
}

// WithOpenAPITemplateData overrides the template data provider that runs for
// each request to the HTML endpoint.
func WithOpenAPITemplateData(provider TemplateDataProvider) InfoOption {
	return func(ih *InfoHandler) {
		if provider != nil {
			ih.dataProvider = provider
		}
	}
}

// WithProbeTimeout sets the total time budget for a liveness or readiness
// request. An earlier client deadline takes precedence. The default is 2s.
func WithProbeTimeout(timeout time.Duration) InfoOption {
	return func(ih *InfoHandler) {
		if timeout > 0 {
			ih.probeTimeout = timeout
		}
	}
}

// WithLivenessChecks replaces the liveness checks. They run in sequence until
// the first failure. Keep dependency checks in WithReadinessChecks.
func WithLivenessChecks(checks ...ProbeFunc) InfoOption {
	return func(ih *InfoHandler) {
		ih.livenessChecks = boundedChecks(checks)
	}
}

// WithReadinessChecks replaces the readiness checks. They run in sequence
// until the first failure. Use probe.Parallel to group independent checks.
func WithReadinessChecks(checks ...ProbeFunc) InfoOption {
	return func(ih *InfoHandler) {
		ih.readinessChecks = boundedChecks(checks)
	}
}

// WithUIType sets the OpenAPI documentation UI to use. Supported values are
// UIStoplight (default), UIScalar, UISwaggerUI, and UIRedoc.
func WithUIType(uiType UIType) InfoOption {
	return func(ih *InfoHandler) {
		switch uiType {
		case UIScalar:
			ih.openapiTemplate = templateScalar
		case UISwaggerUI:
			ih.openapiTemplate = templateSwaggerUI
		case UIRedoc:
			ih.openapiTemplate = templateRedoc
		default:
			ih.openapiTemplate = templateStoplight
		}
	}
}

// WithOfflineOpenAPI selects the self-contained OpenAPI 3 explorer. Its
// requests stay under the same-origin base URL. A documented HTTP bearer
// scheme enables an in-memory token field and $API_TOKEN in client examples.
func WithOfflineOpenAPI() InfoOption {
	return withExplorer("", false)
}

// WithHatchExplorer selects the offline OpenAPI explorer with a project
// name and the $HATCH_API_TOKEN hint. Both offline viewers use Hatch branding.
func WithHatchExplorer(projectName string) InfoOption {
	return withExplorer(projectName, true)
}

// WithHatchTrace enables the trace command on a Hatch explorer when the
// application has an operations dashboard. The browser never opens that
// dashboard or asks for its credentials. The command runs in the project.
func WithHatchTrace() InfoOption {
	return func(ih *InfoHandler) { ih.hatchTrace = true }
}

// WithHatchLiveFlow enables WithHatchTrace and an optional link to a local
// Protoflow dashboard. Pass the running service's actual listener ports.
// Only direct HTTP loopback visits to the configured API port get the link.
// A click transfers a short public correlation ID, never credentials.
func WithHatchLiveFlow(apiPort, dashboardPort int) InfoOption {
	return func(ih *InfoHandler) {
		ih.hatchTrace = true
		ih.hatchAPIPort, ih.hatchDashboardPort = apiPort, dashboardPort
	}
}

func (ih *InfoHandler) liveFlowPort(r *http.Request) int {
	api, dashboard := ih.hatchAPIPort, ih.hatchDashboardPort
	if !ih.hatchExplorer || r == nil || r.TLS != nil || api < 1 || api > 65535 ||
		dashboard < 1 || dashboard > 65535 || api == dashboard {
		return 0
	}
	suffix := ":" + strconv.Itoa(api)
	for _, host := range []string{"127.0.0.1", "localhost", "[::1]"} {
		if r.Host == host+suffix || (api == 80 && r.Host == host) {
			return dashboard
		}
	}
	return 0
}

func withExplorer(projectName string, hatch bool) InfoOption {
	return func(ih *InfoHandler) {
		ih.openapiTemplate = templateOpenAPIOffline
		ih.hatchExplorer = hatch
		ih.dataProvider = func(r *http.Request, baseURL string) any {
			return map[string]any{
				"BaseURL":      baseURL,
				"LiveFlowPort": ih.liveFlowPort(r),
				"HatchAPIPort": ih.hatchAPIPort,
				"ProjectName":  projectName,
				"Hatch":        hatch,
				"HatchTrace":   hatch && ih.hatchTrace,
				"HasAsyncAPI":  ih.asyncapiProvider != nil,
				"License":      hatchLicense,
			}
		}
	}
}

// WithAsyncAPIProvider sets the source of the AsyncAPI JSON document that backs
// the AsyncAPI documentation endpoints.
func WithAsyncAPIProvider(provider AsyncAPIProvider) InfoOption {
	return func(ih *InfoHandler) {
		if provider != nil {
			ih.asyncapiProvider = provider
		}
	}
}

// WithOfflineAsyncAPI selects a self-contained viewer for AsyncAPI 2 and 3.
// Its only network request loads the same-origin AsyncAPI JSON document.
func WithOfflineAsyncAPI() InfoOption {
	return func(ih *InfoHandler) {
		ih.asyncapiTemplate = templateAsyncAPIOffline
		ih.asyncapiDataProvider = func(_ *http.Request, baseURL string) any {
			return map[string]any{
				"BaseURL":    baseURL,
				"HasOpenAPI": ih.swaggerProvider != nil,
				"Hatch":      ih.hatchExplorer,
			}
		}
	}
}

// WithAsyncAPITemplate injects a custom html/template instance used to render
// the AsyncAPI viewer page. Callers can parse templates from disk or embed them
// via go:embed before passing them in.
func WithAsyncAPITemplate(tmpl *template.Template) InfoOption {
	return func(ih *InfoHandler) {
		if tmpl != nil {
			ih.asyncapiTemplate = tmpl
		}
	}
}

// WithAsyncAPITemplateData overrides the template data provider that runs for
// each request to the AsyncAPI HTML endpoint.
func WithAsyncAPITemplateData(provider AsyncAPITemplateDataProvider) InfoOption {
	return func(ih *InfoHandler) {
		if provider != nil {
			ih.asyncapiDataProvider = provider
		}
	}
}

// OpenAPISpecURL returns the OpenAPI JSON endpoint under the given prefix.
func OpenAPISpecURL(baseURL string) string {
	return strings.TrimRight(baseURL, "/") + "/info/openapi.json"
}

// AsyncAPISpecURL returns the AsyncAPI JSON endpoint under the given prefix.
func AsyncAPISpecURL(baseURL string) string {
	return strings.TrimRight(baseURL, "/") + "/info/asyncapi.json"
}

func defaultTemplateDataProvider(_ *http.Request, baseURL string) any {
	return map[string]any{
		"BaseURL": baseURL,
	}
}
