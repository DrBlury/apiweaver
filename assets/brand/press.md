# APIWeaver

[Source and setup](https://github.com/DrBlury/apiweaver)

## Short description

Build and test Go HTTP APIs against an OpenAPI contract.

## Product introduction

APIWeaver adds request validation, structured problems, health checks and interactive documentation to Go HTTP services. A service can publish OpenAPI and AsyncAPI documents. With [Hatch metadata](../../info/README.md#follow-a-request), the bundled viewers link HTTP operations to their event channels.

## Demo idea

Run `go run github.com/drblury/apiweaver/examples/quotes@v1.0.0` with Go 1.25.4 or newer. Open the printed URL and send the sample request for a total of 3180 cents. Switch to **JSON**, change `quantity` to zero and send again. Match the 400 problem’s `traceId` to the request ID. See the [walkthrough](../../README.md#run-the-example).

## Image description

A continuous lilac ribbon interwoven into a three-sided knot.

## Preview

![A continuous lilac ribbon interwoven into a three-sided knot.](social.svg)
