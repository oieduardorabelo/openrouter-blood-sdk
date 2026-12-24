# OpenRouter SDK for Blood

Target the public API of [Go SDK v0.9.270](https://github.com/OpenRouterTeam/go-sdk/tree/v0.9.270) at commit `2267f31f4af9992714219df43e8d56de28127aa9`. Match HTTP behavior and expose typed Blood calls. Use the Go SDK only as a reference and test oracle. Consumers should need no Go runtime.

**First release** — full coverage, tagged `v0.0.1`. Full coverage means all 216 methods across 44 resources in [the operation inventory](operations.csv), including the two pairs sharing routes.

## Roadmap

**Next up** — Automate schema updates.

The SDK supports all 216 upstream operations. `Beta.Responses.Send` is an alias of `respond`, and the setup guide is served at two addresses. Both regular and streaming chat use `Chat.Send`. A checked item means the feature works in the current SDK. See the [code layout](#code-layout) for where things are.

### Phase 1 — Foundation

- [x] Blood package setup
- [x] HTTP transport, on Blood's `http` package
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

### Phase 7 — All operations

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

## Code layout

Everything in `src` is one namespace, `openrouter`. Folders only group files. `pub` items are the API. `priv` items can change at any time.

| Folder | Contents |
| --- | --- |
| `src/core` | `Client`, `Transport`, the default HTTPS transport, errors, retries, stream events and JSON helpers |
| `src/chat` | Chat, streaming, tools, JSON output, usage, routing and the Responses API |
| `src/models` | Model lists, providers and endpoints |
| `src/media` | Images, audio and video |
| `src/text` | Embeddings, rerank and decisions |
| `src/files` | File uploads and batches |
| `src/account` | API keys, credits, generations, purchases, presets and workload tokens |
| `src/generated` | Written by `tools/generate`. Never edit by hand |
| `tests/http` | Tests with fakes (`fakes.blood`) and a local server (`server.blood`) |
| `tests/compat` | Comparison with the Go SDK |
| `tests/live` | Optional checks against OpenRouter |

## Rules

- The SDK owns requests, replies, streams, retries, deadlines and cancellation. HTTP and TLS belong to Blood's `http` and `http.tls` packages and are tested there.
- Plain HTTP works on loopback only. Never put the key, headers or raw bodies in `Error.message()`.
- Never retry once a stream or a paid reply has started. Retries are off by default, unlike in Go.
- Test credit purchases, and account calls that create, change or delete, against fakes only.
- Keep unknown enum values and unknown fields from breaking a reply.

## Generated code

`tools/generate` writes 149 calls from the OpenAPI spec, mostly management. The output is `src/generated/` and `tests/http/generated/`, made from the pinned `tools/generate/openapi.json`. Never edit those by hand.

```sh
blood build generate.main -o .blood/generate
.blood/generate                  # write the code again
.blood/generate pin full.json    # first, when the spec changes
```

`full.json` is the upstream YAML spec converted to JSON. The pinned copy comes from the file with SHA-256 `5193f253332ef80bc549c0dae8b57bea5e90ff2df9ae0ebae7b8897a27fa9903`. The tool prints every field it keeps as raw JSON. Clear names for shared types are in `better` in `types.blood`.

## Compatibility tests

`tests/compat` compares both SDKs on this machine only. It needs Go, no key and no network after the first build. A Blood program makes every call to a local server, eight times each. A Go program turns each request back into Go arguments and sends it through the Go SDK. Method, path, query, headers and body must match. Replies are built from the Go types with all fields, few fields and other enum values, and both SDKs must read them.

```sh
blood build compat.main -o .blood/compat
(cd tests/compat && go build -o ../../.blood/compat-go .)
.blood/compat-go    # from the repository root, takes a few seconds
```

Accepted differences and their reasons are in `intended` in `main.go`. An entry that no longer happens fails the run. Error replies and retries are not compared.

### Missing options

Every operation is there, but not every option. [`tests/compat/gaps.txt`](../tests/compat/gaps.txt) lists each Go option that our calls never send and each reply field that Blood does not read. For the generated calls an entry can also mean that the option exists, but no call tests it.

A new gap fails the comparison. After you add an option, set it in `handwritten_calls.blood`. When you accept a gap, write the list again with `.blood/compat-go gaps` and read the diff.

## Before a release

Run Blood check, test and lint from the package root. Before a tag, install the package in a new app outside this repo and run `blood check` there. Some rules only apply to fetched packages. Compile examples and verify regeneration leaves a clean tree. Require a fixture for every method and error tests per response family. Report missing methods by resource and operation. Count 216 methods and 214 distinct method/path pairs at this tag. On upgrades, diff the schema and inventory before updating these counts.
