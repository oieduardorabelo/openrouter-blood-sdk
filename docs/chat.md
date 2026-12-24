# Chat features

Use the same Chat with `client.chat(chat)?` or `client.stream(chat) { chunk => ... }?`. Choose a model that supports the requested inputs and parameters. The [live tests](../tests/live/main.blood) show complete calls.

## Structured JSON

Define the result type at module scope.

```blood
@derive(std.Json)
struct Planet { name: str }
```

Request an object with `chat.json_object()` or provide a strict schema.

```blood
let chat = openrouter.Chat.prompt("liquid/lfm-3-1.7b:free", "Return Earth as JSON.")
let schema = "{\"type\":\"object\",\"properties\":{\"name\":{\"type\":\"string\"}},\"required\":[\"name\"],\"additionalProperties\":false}"
chat.json_schema("planet", schema)
let response = client.chat(chat)?
let planet = response.decode<Planet>()?
```

The SDK checks that the schema is a JSON object. The provider handles schema enforcement. Decoding reads the first choice and fails with `Error.Decode` for missing or incompatible text. For a stream, concatenate the text deltas for one choice before calling `std.json.decode<Planet>`.

## Function calls

Use the same schema to describe arguments. A tool choice can be `auto`, `none` or `required`. You can also set `chat.parallel_tool_calls`.

```blood
let chat = openrouter.Chat.prompt("liquid/lfm-3-1.7b:free", "Look up Earth.")
chat.tool("lookup", "Look up a planet by name", schema)
chat.tool_choice = .Some("required")
let response = client.chat(chat)?
let calls = response.tool_calls()
if !calls.is_empty() {
    chat.assistant_calls(calls)
    for call in calls {
        let planet = call.decode<Planet>()?
        if call.function.name == "lookup" && planet.name == "Earth" {
            chat.tool_result(call.id, "Earth has one moon.")
        } else {
            chat.tool_result(call.id, "Unknown request")
        }
    }
    chat.tool_choice = .Some("none")
    let answer = client.chat(chat)?
}
```

The application decides which functions to execute. Validate the name and arguments before taking action. For streamed calls, create one `openrouter.ToolCalls.new()` per choice. Push each item in `choice.delta.tool_calls` in arrival order. Call `finish()?` after the stream. It reports incomplete or out-of-order calls. The [chat tests](../tests/http/chat_tests.blood) show this pattern.

A thinking model works better when it gets its thoughts back with its tool calls. Put `reasoning_details` of the reply into the assistant `Message`, unchanged. In a stream, push each item of `choice.delta.reasoning_details` to one `openrouter.ReasoningDetails.new()` and use its `finish()?`. Other models may refuse them.

## Multimodal input

```blood
let chat = openrouter.Chat.new("openrouter/free")
chat.user_parts([
    .Text("Describe the image."),
    .Image(openrouter.MediaURL { url: image_url })
])
```

Keep parts in the order the model should receive them. Use a URL or image data URI for `image_url`. Other parts include `.Video(openrouter.MediaURL { url: video_url })`, `.Audio(openrouter.AudioInput { data: base64_audio, format: "wav" })` and `.File(openrouter.FileInput { filename: "report.pdf", file_data: pdf_data_uri })`. A file can also use `file_id`.

Replies keep text only. If a reply has other parts, such as images, the SDK drops them.

## Reasoning and routing

```blood
chat.reasoning = .Some(openrouter.Reasoning { effort: .Some("low"), exclude: .Some(true) })
chat.provider = .Some(openrouter.Provider {
    require_parameters: .Some(true)
    allow_fallbacks: .Some(false)
})
chat.fallbacks = ["another/model"]
```

Use either reasoning effort or a reasoning token budget (`max_tokens`). Set `enabled` to explicitly request or disable reasoning. Read returned reasoning from `message.reasoning` or `delta.reasoning`.

When the model refuses, its words come in `message.refusal` or `delta.refusal`, and `content` is empty. The finish reason can still be `stop`.

Provider options include `order`, `only`, `ignore`, `sort`, `zdr` and `max_price`. Provider fallback controls alternate providers for one model. Model fallback sends the primary model first in `models`, followed by your ordered alternatives. Each model can have different prices and capabilities. The server handles selection within a single request.

## Prompt cache

```blood
chat.cache_control = .Some(openrouter.CacheControl {})    // or { ttl: "1h" }
chat.session_id = "chat-7"
```

The provider keeps the long, equal start of your requests. Reading it again costs less, and writing it can cost more. Some models need `cache_control`, and others cache without it. Requests with the same `session_id` go to the same provider. `Usage.cached_tokens` and `Usage.cache_write_tokens` show if it works. Both fields are in `ResponseRequest` too.

## More options

`seed`, `top_k`, `frequency_penalty`, `presence_penalty`, `service_tier` and `user` are sent as they are, and a provider can ignore them. Penalties go from -2 to 2. `ResponseRequest` has all of them but `seed`.

## Usage across requests

```blood
let totals = openrouter.UsageTotals {}
totals.record(response.usage)
let usage = client.stream_usage(chat) { chunk =>
    // Process this chunk.
    true
}?
totals.record(usage)
```

`cached_tokens()` and `cache_write_tokens()` of a usage are parts of `prompt_tokens`, and `reasoning_tokens()` is a part of `completion_tokens`, so do not add them again. They are 0 when the server does not say them. `UsageTotals` sums them too.

Record each request once. `stream_usage` requests usage and returns the last available snapshot. Early cancellation can leave it missing or incomplete. `reported_cost` sums known costs. Check `missing_cost` and `missing_usage` before treating totals as complete. Use provider billing records for reconciliation.

## Response headers and router metadata

```blood
let reply = client.chat(chat)?
let id = reply.headers.get("X-Generation-Id")
```

`Models`, `Completion` and `Error.Api` have a `headers` field. `client.stream` returns `Headers` when the stream ends or you cancel it. `stream_usage` returns usage only. For both, set `chat.include_usage` and read `chunk.usage` inside `client.stream`.

`get` ignores case and returns the first value. Use `headers.items` for repeated names. Headers can hold cookies, so JSON encoding writes `null` instead. A failed stream keeps its headers only in `Error.Api`.

```blood
chat.metadata = "enabled"
let reply = client.chat(chat)?
if reply.openrouter_metadata is .Some(meta) { std.sys.Stdio.eprintln(meta.summary ?? "") }
```

Router metadata covers the requested model, strategy, region, attempts and generation time. Streams send it in `chunk.openrouter_metadata`. Candidate endpoints, router parameters and plugin stages are not decoded yet.

## Cancellation

SDK calls follow Blood task scopes. Cancelling a scope with `Task.cancel`, `race` or `CancelToken.cancel` stops the call and closes its connection. No extra setup is needed.

```blood
scope {
    let token = std.tasks.scope_token()
    let stopper = fork { stop_when_asked(token) } // Your function. It calls token.cancel().
    let result = try client.chat(chat)
    std.tasks.Task.join_ok(move stopper)
    if result is .Err(.Cancelled) { std.sys.Stdio.eprintln("Stopped.") }
}
```

A cancelled call fails with `Error.Cancelled`, usually within 50 ms. This works before the first response, between stream events and during retry backoff. It cannot interrupt your own stream callback. A request that already reached OpenRouter may still be billed.
