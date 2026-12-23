# OpenRouter SDK for Blood

Target the public API of [Go SDK v0.9.270](https://github.com/OpenRouterTeam/go-sdk/tree/v0.9.270) at commit `2267f31f4af9992714219df43e8d56de28127aa9`. Match HTTP behavior and expose typed Blood calls. Use the Go SDK only as a reference and test oracle. Consumers should need no Go runtime.

**First release** — full coverage, tagged `v0.1.0`. Full coverage means all 216 methods across 44 resources in [the operation inventory](operations.csv), including the two pairs sharing routes.

## Roadmap

**Next up** — Automate schema updates.

The SDK supports all 216 upstream operations. `Beta.Responses.Send` is an alias of `respond`, and the setup guide is served at two addresses. Both regular and streaming chat use `Chat.Send`. A checked item means the feature works in the current SDK. Full parity requires the checks in the [implementation notes](#implementation-notes).

### Phase 1 — Foundation

- [x] Blood package setup
- [x] HTTP transport with libcurl
- [x] Bearer authentication
- [x] Error handling
- [x] Timeouts and opt-in retries
- [x] dotenv integration in examples
- [x] Model listing and filters
- [x] Text chat
- [x] Streaming
- [x] Live API verification for models, chat and streaming

### Phase 2 — Chat features

- [x] Temperature, max tokens, top-p and stop sequences
- [x] System prompts
- [x] Multi-turn conversations
- [x] Structured JSON outputs
- [x] Tool calling
- [x] Multimodal input
- [x] Reasoning controls
- [x] Provider routing
- [x] Model fallback
- [x] Usage and cost tracking across requests

See the [chat guide](chat.md) for examples and limits. Local tests cover all five input types. Live checks passed for schemas, tools and streaming. Free image providers returned HTTP 429 or 503.

### Phase 3 — Developer experience

- [x] Replace Python integration tests with Blood tests
- [x] Expose response headers and metadata
- [x] Cancel requests before the first response or between stream events
- [x] Support custom transports
- [x] Simplify error handling
- [x] Add runnable examples for new features

### Phase 4 — Core API coverage

- [x] Model details and count
- [x] Providers
- [x] Endpoints
- [x] Credits balance
- [x] Credit purchases, which spend real money
- [x] Generations
- [x] Embeddings for text
- [x] Rerank for text
- [x] Responses API

See the [Responses guide](responses.md). `buy_credits` and `get_purchase` were only tested against fakes.

### Phase 5 — Media and files

- [x] Image generation
- [x] Audio transcription
- [x] Text-to-speech
- [x] Video generation
- [x] File uploads
- [x] Batch requests

See the [media guide](media.md) for examples and gaps.

### Phase 6 — Management APIs

- [x] API keys
- [x] OAuth
- [x] Organizations
- [x] Workspaces
- [x] Guardrails
- [x] Analytics
- [x] Presets
- [x] Remaining management resources

See the [management guide](management.md). Only `get_current_key` was tested live. The other calls need a management key and were tested against fakes.

### Phase 7 — Full SDK parity

- [x] Generate Blood code from OpenAPI
- [ ] Automate schema updates
- [x] Run compatibility tests against the Go SDK
- [x] Cover all 216 upstream operations
- [x] Publish the SDK

## Source of truth

- The inventory comes from the receiver methods, URL builders and HTTP requests in the tagged root Go files. Paths are relative to the operation's server. The default is `https://openrouter.ai/api/v1`. Both Alpha operations use `https://openrouter.ai` with paths starting in `/api/alpha/`.
- Use the tagged [.speakeasy/out.openapi.yaml](https://github.com/OpenRouterTeam/go-sdk/blob/v0.9.270/.speakeasy/out.openapi.yaml) for schemas. The [workflow](https://github.com/OpenRouterTeam/go-sdk/blob/v0.9.270/.speakeasy/workflow.yaml) applies overlays for headers, enums, boolean queries and a deprecated alias. Pin the processed file by checksum before generation.
- Resolve differences using the inventory's Go source column, `models/operations`, `models/components` and `models/sdkerrors`. Keep `Beta.Responses.Send` as a deprecated alias of `Responses.Send`. Keep both transcription calls because one sends JSON and the other multipart data.
- Preserve upstream license and attribution when redistributing upstream material. Record any intentional differences in the release notes.

## Implementation notes

Each numbered step is a separate change with tests. Split large resource groups into one commit per resource.

### 1. Prove the transport and JSON design

Use Blood 0.0.19 build 54f5e63e. In a temporary directory outside this repo run the following commands.

```sh
blood new --lib openrouter
cd openrouter
blood check && blood test && blood lint
```

Bring the generated package.blood and lib.blood into the repo root. Keep the existing Git history. Expose the client and resource modules from lib.blood. Keep transport, codecs and generated types separate.

- Define a Blood service for sending requests and reading bounded byte chunks. Inject a fake for tests. A response owns its stream and closes it on completion, cancellation or error.
- [Blood](https://blood-lang.org/) warns against production use of its current TLS implementation. Prototype a separate libcurl adapter using a small C wrapper and Blood's `extern service`. Use `blood guide ffi` to declare symbols and link dependencies. Keep certificate and hostname checks enabled. Prevent redirects from forwarding secrets. Document the native dependency and required FFI grant.
- Prove that a local server can deliver a first chunk while the connection stays open. Test cancellation, timeout, invalid certificates and cleanup. Reject a transport that buffers the whole stream.
- Try `@derive(std.Json)` on a simple model and `std.json.Cursor` on a union. Round-trip absent, null and present fields separately. Preserve unknown enum strings. Write explicit codecs where derivation loses information.

Proceed once these tests pass on the local Mac. Record tested compiler and libcurl versions.

### 2. Ship one complete read request

Implement client defaults, per-call overrides, base URL joining, encoded path and query values, bearer key or key provider, optional HTTP-Referer and X-Title, timeout and redacted diagnostics. Respect each operation's auth requirements. Return status, headers and typed data. Separate transport, timeout, decoding and API failures. Retain bounded error details for unknown responses.

Start with `Models.List` in models.go. Compare a fake request against the Go client using its WithClient hook and synthetic credentials. Test query filters, empty and populated lists, extra fields, malformed JSON, 401, 429 and unexpected content types. Run the same happy path through a loopback server.

### 3. Add chat and streaming

Implement `Chat.Send` from chat.go with text messages, model, stream flag and optional X-OpenRouter-Metadata. Decode choices, finish reasons and usage. Dispatch by response content type. Expose a typed completion or a stream with next and close operations.

Test JSON and server-sent events from saved fixtures. Split UTF-8 and CRLF across chunks, ignore comments, join multiline data, handle [DONE], in-stream errors and early disconnects. Bound event size. Verify the first delta arrives before EOF and no request restarts after a delta.

Use a fake clock to test retry delays, deadline and attempt limits. Go chat defaults to backoff on connection errors and 5xx responses. Propose opt-in retries for billable POSTs to limit duplicate charges. Document this difference and provide a Go-compatible setting. Never replay an unreadable body.

Publish runnable examples for listing models, chat and streaming. Make live tests optional and require explicit opt-in for paid calls. Keep credentials out of fixtures and logs.

### 4. Generate the remaining typed API

Build a deterministic development tool that reads the pinned schema, resolves references and emits Blood models, codecs and request builders. Map operation IDs to inventory rows with explicit overrides for aliases and media types. Keep handwritten transport and streaming code outside generated files. Fail on unmapped operations, name collisions or unsupported schemas.

First regenerate the models and chat subset and rerun the same fixtures. Expand chat to tools, multimodal content, structured output and provider routing. Test tagged and untagged unions, numeric ranges, recursive types and unknown response fields. Require two runs to produce identical output.

`tools/generate` does this for 149 calls, mostly management. It writes `generated/` and `tests/http/generated/` from the pinned `tools/generate/openapi.json`. Never edit those by hand.

```sh
blood build generate.main -o .blood/generate
.blood/generate                  # write the code again
.blood/generate pin full.json    # first, when the spec changes
```

`full.json` is the upstream YAML spec converted to JSON. The pinned copy comes from the file with SHA-256 `5193f253332ef80bc549c0dae8b57bea5e90ff2df9ae0ebae7b8897a27fa9903`. The tool prints every field it keeps as raw JSON. Clear names for shared types are in `better` in `types.blood`.

### 5. Finish coverage and release

| Order | Scope | Required checks |
| --- | --- | --- |
| 1 | Remaining models, providers, endpoints, generation data, credits, embeddings, rerank and Responses | Path escaping, usage, arrays, typed response events and alias equivalence |
| 2 | Files, batch, images, speech, transcription and video | Multipart boundaries, binary data, polling, cancellation and bounded downloads |
| 3 | Keys, OAuth, workspaces, organization, SCIM, guardrails, vault and other management calls | Auth selection, pagination termination, secret redaction and empty responses |
| 4 | Alpha and every remaining inventory row | Server selection, status mapping and complete inventory comparison |

For each row, capture a Go request with a fake HTTP client and return a synthetic success or error. Compare Blood method, URL, relevant headers, normalized body and decoded result. Ignore volatile headers and multipart boundary values. Exercise destructive operations only against fakes.

### Compatibility tests

`tests/compat` compares both SDKs on this machine only. It needs Go, no key and no network after the first build. A Blood program makes every call to a local server, eight times each. A Go program turns each request back into Go arguments and sends it through the Go SDK. Method, path, query, headers and body must match. Replies are built from the Go types with all fields, few fields and other enum values, and both SDKs must read them.

```sh
blood build compat.main -o .blood/compat
(cd tests/compat && go build -o ../../.blood/compat-go .)
.blood/compat-go    # from the repository root, takes a few seconds
```

Accepted differences and their reasons are in `intended` in `main.go`. An entry that no longer happens fails the run. Error replies, retries and fields that Blood does not offer are not compared.

Run Blood check, test and lint from the package root in CI. Before a tag, install the package in a new app outside this repo and run `blood check` there. Some rules only apply to fetched packages. Compile examples and verify regeneration leaves a clean tree. Require a fixture for every method and error tests per response family. Report missing methods by resource and operation. Count 216 methods and 214 distinct method/path pairs at this tag. On upgrades, diff the schema and inventory before updating these counts.
