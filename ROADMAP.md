# APIWeaver roadmap

[Features in v1.0.0](docs/FEATURES.md) · [Developer checks](CONTRIBUTING.md) · [Package guides](README.md#add-to-a-service)

These are proposed additions and tests, in priority order. Each item names the result a maintainer should be able to reproduce before documenting support.

## 1. Protect existing clients on upgrade

| Work | Acceptance test |
| --- | --- |
| **Add an API compatibility check** for the public Go packages. | Compare exports with the last v1 release. Compile the same small consumer against both versions, including custom middleware, error classification, document providers and probes. Fail a test fixture that removes an option or changes a signature. |
| **Exercise an independent client through a reverse proxy.** Extend the [prefixed explorer fixture](examples/quotes/browser_test.go) with a real proxy and the [quote service](examples/quotes/main.go). | Run at the root and under a stripped prefix. Compare HEAD and GET, documented errors, preflight, request IDs and conditional document reads. Verify a wrong prefix produces no business call. |
| **Check the request boundary with generated inputs.** Extend the [JSON cases](router/json_request_test.go) and [decoder tests](responder/contract_test.go) with fuzz tests. | Include escaped duplicate names, invalid UTF-8, nested arrays, boundary sizes and a second JSON value. Compare fixed-length and chunked requests. Check every rejected call leaves the handler count at zero. Keep minimized regressions in the ordinary suite. |
| **Test a real interrupted submission across all three projects.** The current browser suite controls [receipt timing and errors](tests/browser/browser.test.js) with simulated responses. | Use a released Hatch service with a PostgreSQL queue. Interrupt a reply after acceptance, retry the same key and verify the original submission ID, one business change and one matched receipt. Check that changing the input returns 409. Confirm that dashboard credentials stay separate from the API client. |

## 2. Make more contracts usable in the explorer

| Work | Acceptance test |
| --- | --- |
| **Support repeated query values.** Start with OpenAPI `form` arrays with `explode: true`. | Submit two tags, duplicates, spaces and an omitted array. Compare the values received from the browser and each of the [four exported clients](info/README.md#export-a-client-example). Explain unsupported serialization styles before sending. |
| **Distinguish absent bodies, explicit nulls and empty values.** Start with optional JSON request bodies and nullable scalar fields. | Check the exact bytes for an absent body, `null`, `{}`, an empty string, zero and false. Switch editors without discarding input. Reopen a history entry without reissuing a write. |
| **Explain why a form or operation is unavailable.** Point to the conflicting rule and suggest a supported request path. | Test composed schemas, external references, unsupported authentication and inputs beyond the [field limits](info/README.md#edit-an-address-and-a-list-of-items). Keep the original text recoverable. Verify keyboard focus and the explanation at 320 px in all three browser engines. |

## 3. Add evidence for production planning

- **Probe recovery under sustained failure.** Run the [bounded checks](probe/README.md#keep-checks-bounded) against live SQL and MongoDB instances. Pause and restore each dependency. Record deadlines, active callbacks and recovery time under concurrent readiness requests. Verify liveness stays independent.
- **Measure large contracts and responses.** Publish reproducible fixtures, toolchain versions and measurements for validation, viewer startup and search. Include cyclic references, long channel chains and responses just below and above the preview limit. Check memory use and input responsiveness before proposing performance targets.
- **Explore response validation in tests.** Prototype a helper for matching status, content type, declared headers and JSON schema against the operation. Prove it catches an incorrect total type and a missing required header while allowing HEAD and empty 204 responses. Test this helper without adding work to production requests.

When an item ships, add its defaults, limits and a link to a passing test in the [feature list](docs/FEATURES.md). Record client-visible changes in the upgrade guide.
