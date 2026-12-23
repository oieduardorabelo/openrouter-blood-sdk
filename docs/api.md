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

`get_credits` needs a management key or an admin's key in an organization. OpenRouter's spec says `send_feedback` needs a management key, but a normal key worked in our live check.

## Buy credits

This spends real money. It needs a management key with billing access and a wallet that signs payments. The SDK does not sign or pay. Read `client.get_purchase_guide()?` for wallets, fees and recovery. `get_purchase_skill` has the same topic as a skill file for coding agents.

1. Call `buy_credits` without a payment. It returns `Quote` with the ways to pay. Nothing is charged.
2. Pay one challenge with your wallet, which gives a signed credential.
3. Call again with the same amount and `idempotency_key`, and the credential in `payment`. It returns `Paid`.
4. Poll `get_purchase(id)` until `state()` is no longer `Running`. `Completed` means the credits arrived.

```blood
let step = client.buy_credits(openrouter.PurchaseRequest { credit_amount_usd: "10.00", idempotency_key: key })?
if step is .Quote { challenges } {
    for challenge in challenges { std.sys.Stdio.eprintln(challenge) }
}
```

`buy_credits` is never retried. If a paid call fails, the money may be gone. Repeat it with the same key and credential, and do not pay a new challenge.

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

## Decisions

Some models answer typed questions instead of writing text. They return a yes or no, a choice or a score, with probabilities.

```blood
let request = openrouter.DecisionRequest.about("perplexity/pplx-decider-flash-v1.3:free", "The page is blank after I click Pay.")
request.yes_no("bug", "Is the customer reporting a defect?", openrouter.YesNo { yes: "Something is broken.", no: "It is a question." })?
request.score("urgency", "How urgent is this?", ["Can wait", "This week", "Now"])?
let result = client.decide(request)?
if result.answers.get("bug")? is .YesNo { probability } && probability > 0.5 { std.sys.Stdio.eprintln("bug") }
```

- `choice` picks one key from a map. `question` takes any other type as JSON, such as `extract_number`.
- `Extracted` has a `value`, or `None` when the model found no answer. `raw` has each answer as JSON with every extra field.
- Use `asset` to add an image or PDF. For a list of parts as input, set `state` to `.Json { json }`.
- `route` selects the address: `Decisions` by default, `SystemOne`, or the older `Alpha`.

`client.extract(request)?` reads typed values with an extraction model. Add them to an `ExtractionRequest` with `field(key, "date", "")` or `field_json`. It is alpha, so its shape may change. It was only tested against a fake.
