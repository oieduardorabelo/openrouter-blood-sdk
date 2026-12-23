# Management

These calls need a [management key](https://openrouter.ai/docs/guides/overview/auth/management-api-keys), which is separate from a normal API key. A normal key gets `Api` with status 401. The exception is `get_current_key`, which works with any key.

## API keys

| Method | Returns |
| --- | --- |
| `client.get_current_key()?` | `CurrentKey`, with usage, limits and budgets of the key in use |
| `client.list_keys(openrouter.KeyFilters {})?` | `Vec<ApiKey>`. Use `offset` for the next page |
| `client.get_key(hash)?` | `ApiKey` |
| `client.create_key(request)?` | `NewKey` |
| `client.update_key(hash, update)?` | `ApiKey` |
| `client.delete_key(hash)?` | Nothing. Cannot be undone |

```blood
let created = client.create_key(openrouter.KeyRequest {
    name: "Mobile app"
    limit: .Some(25.0)
    limit_reset: .Some(.Monthly)
})?
```

`created.secret` is the key itself. OpenRouter shows it only once. Store it safely and keep it out of logs. `created.info.hash` identifies the key in later calls. `create_key` is never retried, so an error cannot leave you with two keys. After a timeout, check `list_keys` before you try again.

An update changes only the fields you set.

```blood
let key = client.update_key(hash, openrouter.KeyUpdate {
    limit: .Set { value: 50.0 }
    limit_reset: .Clear
    disabled: .Some(false)
})?
```

`Clear` removes a value and `Keep`, the default, leaves it alone. Changes and deletions can take up to 5 minutes to reach every server.
