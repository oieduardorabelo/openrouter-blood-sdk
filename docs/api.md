# Other endpoints

Every call takes a `Client` and fails with `openrouter.Error`. Retries, timeouts, cancellation and custom transports work as they do for chat.

| Method | Returns |
| --- | --- |
| `client.get_model("author/slug")?` | One `Model` |
| `client.count_models("")?` | Number of models. Pass output modalities to filter, such as `"text,image"` |
| `client.list_user_models(openrouter.UserFilters {})?` | Models this key can use |
| `client.list_providers()?` | `Vec<ProviderInfo>` |
| `client.list_endpoints("author/slug")?` | Providers of one model, with price, uptime and latency |
| `client.list_zdr_endpoints()?` | Endpoints with zero data retention. The response is over 1 MB |
| `client.get_credits()?` | Credits bought and used, in US dollars |
| `client.get_generation(id)?` | Final cost, tokens and timing of one request |
| `client.get_generation_content(id)?` | Stored prompt and reply, if the account keeps them |
| `client.send_feedback(feedback)?` | Whether OpenRouter accepted the feedback |
| `client.embed(request)?` | One vector per text |
| `client.rerank(request)?` | Documents ordered by relevance |
| `client.list_embedding_models()?`, `client.list_rerank_models()?` | `Models` |

`get_credits` needs a management key or an admin's key in an organization. `send_feedback` always needs a management key.

## Cost of a request

```blood
let reply = client.chat(chat)?
let generation = client.get_generation(reply.id)?
std.sys.Stdio.eprintln("${generation.total_cost}")
```

A new generation can take a few minutes to appear. Until then the call fails with `Api` and status 404. For the cost right away, read `reply.usage`.

## Embeddings

```blood
let result = client.embed(openrouter.EmbeddingRequest {
    model: "perplexity/pplx-embed-v1-0.6b"
    input: ["Earth", "Mars"]
})?
for item in result.data { std.sys.Stdio.eprintln("${item.embedding.len()} dimensions") }
```

`item.index` is the position in `input`. Set `dimensions`, `input_type` or `provider` when the model supports them. Only text input works for now, not tokens or images.

## Rerank

```blood
let ranked = client.rerank(openrouter.RerankRequest {
    model: "cohere/rerank-5-fast"
    query: "Which planet is red?"
    documents: ["Jupiter is a gas giant.", "Mars has iron oxide."]
    top_n: .Some(1)
})?
let best = ranked.results[0].index
```

Results are ordered by score. `index` is the position in `documents`. Only text documents work for now.
