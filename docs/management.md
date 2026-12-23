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

## Other management calls

Each call below takes the same names as OpenRouter's API. Hover or run `blood show openrouter.Client.NAME` for its arguments.

| Area | Calls |
| --- | --- |
| Workspaces | `list_workspaces`, `get_workspace`, `create_workspace`, `update_workspace`, `delete_workspace`, and calls for members and budgets |
| Organization | `list_organization_members`, `get_organization_settings`, `update_organization_settings` |
| Guardrails | `list_guardrails` and the rest of the set, key and member assignments, and the budget, capacity, model availability and moderation policies |
| Analytics | `get_user_activity`, `get_analytics_meta`, `query_analytics` |
| Rankings and benchmarks | `get_app_rankings`, `get_rankings_daily`, `get_session_cost`, `get_task_classifications`, `get_benchmarks` |
| Keys and secrets | `list_byok_keys`, `list_api_key_tags`, `list_vault_secrets` and the rest of each set |
| Providers and routing | `list_private_providers`, `list_private_endpoints`, `list_provider_routing_configs`, `list_shadow_rules` and the rest of each set |
| People | `list_external_users`, `list_scim_groups`, `list_scim_group_mappings` and the rest of each set |
| Presets | `list_presets`, `get_preset`, `delete_preset`, `restore_preset`, `list_preset_versions`, `get_preset_version` |
| Other | `submit_product_feedback`, `list_observability_destinations`, `list_tools`, `list_container_files`, `create_auth_keys_code`, `exchange_auth_code_for_api_key` |

```blood
let page = client.list_workspaces(openrouter.PageFilters { limit: .Some(20) })?
let workspace = client.update_workspace("mobile", openrouter.UpdateWorkspaceRequest {
    name: .Some("Mobile app")
    description: .Clear
})?
```

- Lists return one page. Pass `offset` for the next one.
- Calls that create something with POST are never retried, even with `max_retries` set.
- An update with nothing set fails with `InvalidConfig` and sends nothing.
- A word from OpenRouter that this SDK does not know becomes `Unrecognized { value }`, so new roles or states do not break your app.
- A few settings can hold several different shapes, such as provider routing rules and account policies. Those are plain `std.json.Value`.

## Presets

A preset saves a model, system prompt and settings under a name. Build it from a request you already have. This runs no model.

```blood
let chat = openrouter.Chat.new("openai/gpt-4o")
chat.system("Answer in one sentence.")
chat.user("Hi")
let preset = client.save_preset_from_chat("short-answers", chat, "")?
```

The last argument is a workspace ID, or `""` for the default. If the slug exists, this adds a new version. `save_preset_from_response` takes a Responses API request, and `save_preset_from_messages` takes the JSON body of an Anthropic Messages request. `delete_preset` only archives, so `restore_preset` can bring it back.

## Workload identity

`create_oauth_token` trades a JWT from an issuer your organization trusts, such as a CI system, for a short-lived key. The client needs no key for this call.

```blood
let token = openrouter.Client {}.create_oauth_token(openrouter.WorkloadToken { subject_token: jwt, scope: "inference" })?
let client = openrouter.Client { key: token.access_token }
```

The key works for `expires_in` seconds. Keep both tokens out of logs.

## Key scope

A management key covers the whole account or one workspace, chosen when you create it. A workspace key can only use some calls. See [OpenRouter's list](https://openrouter.ai/docs/guides/overview/auth/management-api-keys).

## Testing

These calls were only tested against fakes, with the examples from OpenRouter's spec.
