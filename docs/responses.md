# Responses API

An alternative to chat with typed output items. It suits tool loops with reasoning models, because you can send the model's reasoning back unchanged.

```blood
let request = openrouter.ResponseRequest.prompt(model, "Look up Earth.")
request.instructions = "Be brief."
let response = client.respond(request)?
std.sys.Stdio.eprintln(response.text)
```

| Field | Content |
| --- | --- |
| `text`, `reasoning`, `refusal` | Joined text. Empty when there is none |
| `tool_calls` | Function calls, the same type as in chat |
| `incomplete` | Why the reply was cut short, such as `max_output_tokens`. `None` for a full reply |
| `output` | Every item as JSON, including types the SDK does not read |
| `usage`, `headers`, `openrouter_metadata` | Same as in chat |

Most settings match `Chat`: `fallbacks`, `provider`, `reasoning`, `tool_choice`, `temperature`, `top_p`, `stop` and `json_schema`. Read JSON replies with `response.decode<T>()?`. Media works with `request.user_parts` and the chat `Part` type.

## Conversations and tools

OpenRouter stores nothing between calls, so each request holds the whole conversation. `append` adds everything the model returned.

```blood
let request = openrouter.ResponseRequest.prompt(model, "How many moons does Mars have?")
request.tool("count_moons", "Count the moons of a planet", schema)
let first = client.respond(request)?
request.append(first)
for call in first.tool_calls {
    request.tool_result(call.id, "2")
}
let answer = client.respond(request)?
```

For item types without a method, push JSON to `request.input`.

Another server, such as OpenAI with its own `base_url`, may keep responses. `request.store = .Some(false)` asks it not to. Then add `"reasoning.encrypted_content"` to `request.include`, so the reasoning in `append` still works.

## Streaming

```blood
let text = ""
let _ = client.stream_response(request) { event =>
    match event {
        .Text { delta } => text.push(delta),
        .Call { call } => std.sys.Stdio.eprintln(call.function.name),
        .Done { response } => std.sys.Stdio.eprintln(response.id),
        _ => ()
    }
    true
}?
```

`Call` arrives once, with complete arguments. `Done` holds the whole reply. Other events arrive as `Other` with their JSON. Return false to stop.

A reply that failed raises `Failed`, with or without streaming. A stream that ends before `Done` raises `Interrupted`.

## Not supported yet

Built-in server tools such as web search, plugins, annotations as typed data, tool results with pictures or files, pictures by `file_id`, and the background and trace settings. The [full list](PLAN.md#missing-options) comes from a test. Annotations stay in `output`.
