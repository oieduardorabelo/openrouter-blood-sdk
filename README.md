# OpenRouter for Blood

An unofficial [OpenRouter](https://openrouter.ai) SDK for [Blood](https://blood-lang.org/). It covers all 216 operations of [OpenRouter Go v0.9.270](https://github.com/OpenRouterTeam/go-sdk/tree/v0.9.270): chat, streaming, responses, models, embeddings, rerank, images, audio, video, files, batches and account management. Not every option of them is there, see [missing options](docs/PLAN.md#missing-options). No Go runtime required.

Written only in Blood. HTTPS comes from Blood's own `http` and `http.tls` packages. Tested on macOS with Blood 0.0.20.

> [!WARNING]
> Blood calls its TLS code early, unaudited and not for production. Your API key goes through it. To use something else, write a [custom transport](#custom-transport).

[Roadmap](docs/PLAN.md#roadmap) · [Upstream operations](docs/operations.csv) · [Missing options](docs/PLAN.md#missing-options) · [For coding agents](docs/agents.md)

## Install

First add these grants inside `Package { ... }` in your `package.blood`, or to `workspace.blood` if you have one. They let the SDK use Blood's HTTP and TLS packages.

```blood
    grants: [
        Grant { via: ["openrouter", "http"], caps: [.Clock, .Fs, .Net, .Process, .Random, .Scheduler] }
        Grant { via: ["openrouter", "http.tls"], caps: [.Clock, .Fs, .Net, .Process, .Random, .Scheduler] }
        Grant { via: ["openrouter", "http", "schedule"], caps: [.Clock] }
        Grant { via: ["openrouter", "http", "tls"], caps: [.Fs] }
        Grant { via: ["openrouter", "http", "tls.io"], caps: [.Fs, .Net] }
    ]
```

Then add the SDK.

```sh
blood pkg add github:oieduardorabelo/openrouter-blood-sdk@v0.0.3 --name openrouter --caps Clock,Fs,Net,Process,Random,Scheduler
```

## Examples

Clone this repo to run them. [List models](examples/models/main.blood) works without a key.

```sh
blood pkg fetch
blood run models.main
```

For the other examples, create a `.env` file in the repo root. Keep it out of Git.

```dotenv
OPENROUTER_API_KEY=your-key-here
OPENROUTER_MODEL_ID=deepseek/deepseek-v4.1-flash-1214
```

Both are required. The model above is cheap, not free, and runs every example. If you pick another, `image` needs image input, `tools` needs tool calls and `json` needs JSON schemas.

The examples use [blood-dotenv v0.0.5](https://github.com/oieduardorabelo/blood-dotenv/tree/v0.0.5), pinned in `package.lock`. A shell variable takes priority over the file. Run from the repo root. Each call may cost money.

```sh
blood run chat.main
blood run stream.main
```

More examples. `offline` needs no `.env` file.

| Run | Shows |
| --- | --- |
| [`conversation.main`](examples/conversation/main.blood) | System prompt, history and streaming |
| [`json.main`](examples/json/main.blood) | Reply decoded into a struct |
| [`tools.main`](examples/tools/main.blood) | Function calls and results |
| [`image.main`](examples/image/main.blood) | Image input |
| [`cancel.main`](examples/cancel/main.blood) | Stop a request after 2 seconds |
| [`offline.main`](examples/offline/main.blood) | Fake transport and a test. No key or network |

## Use the library

Provide `openrouter.Http` at the application root. The library accepts credentials through `Client.key`. It does not read environment variables.

| Method | Input | Output |
| --- | --- | --- |
| `client.list_models(filters)?` | `Filters` with optional search, pagination, category, sort, modalities and supported parameters | `Models.data` with IDs, names, context lengths, pricing and other common fields |
| `client.chat(chat)?` | `Chat` with a model and a list of text messages | `Completion` with choices, optional text, reasoning, finish reasons and usage |
| `client.stream(chat) { chunk => true }?` | Same chat plus a callback | Calls the callback for each JSON event, including usage-only events. Returns the response `Headers` |

See [other endpoints](docs/api.md) for models, providers, credits, generations, embeddings, rerank and decisions. See the [Responses API](docs/responses.md) guide. See [management calls](docs/management.md) for API keys, workspaces, guardrails, analytics and more. See [media, files and batches](docs/media.md) for images, speech, transcription, video, uploads and batches.

Set `limit` and `offset` to `.None` to omit pagination, for example with category filters. Defaults are 500 and 0. Set `Client.title`, `Client.referer` and `Chat.metadata` for optional OpenRouter headers.

### System prompts and conversation history

```blood
let chat = openrouter.Chat.new("openrouter/auto")
chat.system("Answer in one word.")
chat.user("Name the third planet from the Sun.")

let first = client.chat(chat)?
if first.text() is .Some(answer) {
    chat.assistant(answer)
    chat.user("Name its satellite.")
    let second = client.chat(chat)?
    if second.text() is .Some(text) { std.sys.Stdio.eprintln(text) }
}
```

Each request sends the full history. Add the reply you want to keep with `chat.assistant(text)`. For streaming, collect the text for one choice and append it once after the stream finishes. The SDK never appends replies automatically.

`chat.system(text)` sets or replaces the first system message, even after `Chat.prompt`. `reply.text()` returns the first choice's text or `.None` when unavailable.

See the [chat guide](docs/chat.md) for structured JSON, function calls, multimodal input, reasoning controls, provider and model fallback, and usage totals.

### Chat options

The same options work with `client.chat` and `client.stream`. Unset options stay out of the request.

```blood
let chat = openrouter.Chat.prompt("openrouter/auto", "Name three planets.")
chat.temperature = .Some(0.7)
chat.max_tokens = .Some(100)
chat.top_p = .Some(0.9)
chat.stop = ["END", "\n\n"]
let reply = client.chat(chat)?
```

Temperature accepts 0–2 and top-p accepts 0–1. Set a positive token limit and up to four stop sequences. The SDK sends `max_tokens` as `max_completion_tokens`. Invalid options return `Error.InvalidConfig` before sending.

### Streaming and errors

Streaming is synchronous. Return false from the callback to close the connection early. To stop a call from another task, see [cancellation](docs/chat.md#cancellation). The SDK closes it automatically on completion or error. A clean EOF before `[DONE]` raises `Interrupted`. Provider errors in events raise `Failed`. The client requests the chosen response format explicitly and rejects mismatched content types.

The default timeout is 60 seconds for the entire operation. Retries are off by default. Setting `Client.max_retries` above zero enables backoff for HTTP 5xx and selected connection failures, including on billable POSTs. A retry may duplicate a charge. A POST is not retried once a successful reply has started. This differs from Go's default retry policy.

JSON responses are limited to 128 MiB and SSE events to 16 MiB. HTTP failures expose the status, headers and up to 8 KiB of response text in `Error.Api`. Treat the text and headers as sensitive. Audio, video and file downloads have no size limit, so stop them from the callback if you need one.

Print a readable line with `message()`. It can quote OpenRouter's error text, but never headers or a raw body.

```blood
match (try client.chat(chat)) {
    .Ok(reply) => std.sys.Stdio.eprintln(reply.text() ?? ""),
    .Err(e) => std.sys.Stdio.eprintln(e.message())
}
```

This form works when the call has one error type. Catch errors in `main`. For an uncaught one, Blood prints every field, including the response body and headers.

### Custom transport

`openrouter.Http` uses Blood's `http` package. It speaks TLS 1.3 over IPv4, without proxies or compression. To use a fake, a proxy or another HTTP library, write a layer for `openrouter.Transport` and provide it instead. It has one operation, `send`, which makes one attempt. The SDK still handles retries, decoding and the overall deadline. See the [offline example](examples/offline/main.blood).

A transport must enforce `request.timeout_ms` and should fail with `Timeout`, `Cancelled` or `Transport`. `Dns`, `Connect` and `Lost` can be retried. Requests contain your API key.

Functions that call the SDK need `needs { openrouter.Transport, std.sys.Clock }`. `std.sys.Host` provides the clock.

See [response headers and router metadata](docs/chat.md#response-headers-and-router-metadata) for request IDs, `Retry-After` and routing details.

## Test

Run from the repository root. The [HTTP tests](tests/http) use a temporary loopback server and fake credentials. No paid requests.

```sh
blood check
blood test
blood lint
```

### Optional live checks

Set `OPENROUTER_API_KEY` first. These commands send requests to OpenRouter. The [live driver](tests/live/main.blood) restricts model IDs to free options and sets zero price limits. The exception is `api`, which sends one short chat, embedding and rerank to cheap paid models for under $0.0001 in total. `media` is free. It uploads one small text file and deletes it, then runs one free speech and one free transcription model. `keys` is free and only reads. `responses` costs under $0.0002, `make-image` about $0.024, `make-video` $0.015 and `batch` under $0.0001. Availability and rate limits vary.

```sh
blood build live.main -o .blood/live
.blood/live api
.blood/live media
.blood/live schema
.blood/live tools
.blood/live stream
.blood/live image
```

`api` prints a generation ID. After a few minutes, use it to check generations. `feedback` sends real feedback to OpenRouter.

```sh
.blood/live generation ID
.blood/live feedback ID
.blood/live responses
.blood/live keys
.blood/live make-image
.blood/live make-video FRAME.png
.blood/live batch
.blood/live batch ID
```

## Licence

[Apache 2.0](LICENSE), the same as the Go SDK. See [NOTICE](NOTICE) for the parts that come from it.
