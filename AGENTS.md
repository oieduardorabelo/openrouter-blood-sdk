# OpenRouter SDK for Blood

For agents that change this repo. To build an app with the SDK, read [docs/agents.md](docs/agents.md).

Read [docs/PLAN.md](docs/PLAN.md) first for the code layout, the rules and the roadmap. For Blood itself, run `blood guide` and `blood show NAME`. Do not guess syntax.

## Commands

```sh
blood check
blood test
blood lint
```

- Run one `blood` command at a time in a folder. A second one cancels the first. To run several at once, copy the repo.
- [bandage](https://github.com/anveld-dev/bandage) finds dead and repeated code. Run it before a commit when you have it.
- Lint advice about `http.*`, `tls.*` or `.blood/pkgs` comes from Blood's packages. Only fix advice about our code.
- After a change to a request or a reply, run the [Go comparison](docs/PLAN.md#compatibility-tests).

## Code

- Never edit `src/generated`, `tests/http/generated` or `tests/compat/generated_calls.blood`. Change `tools/generate`, then [run it](docs/PLAN.md#generated-code).
- Use `priv` unless a caller needs the item. Everything is one namespace, so names must be unique across `src`.
- HTTP and TLS belong to Blood. Do not add or test them here.
- One set of states is one enum. Do not use several flags. Keep an unknown case for values from the server.
- Remove fields and types that nothing uses.
- Test with the fakes in `tests/http/fakes.blood`. Use `server.blood` only when the test needs a real connection.
- When you change a public name, update `docs`, `examples` and the README too.

## Ask first

- `.blood/live` sends real requests with the key in `.env`, and some modes cost money. Never print or commit the key.
- Never call `buy_credits` for real, or create, change or delete things on a real account.
- Pushing, tagging and changing the version.
