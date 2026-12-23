# OpenRouter for Blood

A partial Blood SDK based on [OpenRouter Go v0.9.270](https://github.com/OpenRouterTeam/go-sdk/tree/v0.9.270). It lists models, sends text chats and reads chat streams. No Go runtime required.

Tested on macOS with Blood 0.0.19 (54f5e63e) and libcurl 8.7.1. Building requires Clang and libcurl headers. The native adapter uses POSIX APIs.

## Run

From the repository root, build the [demo](examples/demo/main.blood) and list five public models.

```sh
B=/Users/oieduardorabelo/Desktop/blood/.blood/bin/blood
"$B" build demo.main -o .blood/demo
.blood/demo models
```

For chat, set `OPENROUTER_API_KEY` in your shell. Choose a model with `OPENROUTER_MODEL` or use the default `openrouter/auto`. Each command below sends a separate request and may incur charges.

```sh
.blood/demo chat
.blood/demo stream
```

The demo prints to stderr, one line per text fragment in streaming mode. It also accepts `OPENROUTER_TIMEOUT_MS`, `OPENROUTER_RETRIES` and `OPENROUTER_BASE_URL`. Only use a trusted base URL. It receives the API key.

## Use the library

See the [demo package](examples/demo/package.blood) for a workspace dependency with `allow_ffi: true`. Provide `openrouter.Http` at the application root. The library accepts credentials through `Client.key`. It does not read environment variables.

| Method | Input | Output |
| --- | --- | --- |
| `client.list_models(filters)?` | `Filters` with optional search, pagination, category, sort, modalities and supported parameters | `Models.data` with IDs, names, context lengths, pricing and other common fields |
| `client.chat(chat)?` | `Chat` with a model and a list of text messages | `Completion` with choices, optional text, reasoning, finish reasons and usage |
| `client.stream(chat) { chunk => true }?` | Same chat plus a callback | Calls the callback for each JSON event, including usage-only events |

Set `limit` and `offset` to `.None` to omit pagination, for example with category filters. Defaults are 500 and 0. Set `Client.title`, `Client.referer` and `Chat.metadata` for optional OpenRouter headers.

Streaming is synchronous. Return false from the callback to close the connection early. The SDK closes it automatically on completion or error. A clean EOF before `[DONE]` raises `Interrupted`. Provider errors in events raise `Stream`. The client requests the chosen response format explicitly and rejects mismatched content types.

The default timeout is 60 seconds for the entire operation. Retries are off by default. Setting `Client.max_retries` above zero enables backoff for HTTP 5xx and selected connection failures, including on billable POSTs. A retry may duplicate a charge. No retries occur after the first stream bytes. This differs from Go's default retry policy.

JSON responses are limited to 32 MiB and SSE events to 1 MiB. HTTP failures expose the status and up to 8 KiB of response text in `Error.Api`. Treat this text as sensitive. Successful calls return typed data only. Raw response headers, tool calls, multimodal input and other resources are outside this release. See the [plan](docs/PLAN.md) and [upstream inventory](docs/operations.csv).

## Test

Run from the repository root. Integration tests need Python 3 and OpenSSL. They use a temporary loopback server and fake credentials. No paid requests.

```sh
"$B" check
"$B" test
"$B" lint
"$B" build demo.main -o .blood/demo
python3 tests/http_test.py
```
