# Build an app with this SDK

For coding agents. Blood is a new language, so do not guess. Start from a program below, and use `blood show openrouter.NAME` to see any type or call. Do not add `--sig` for a type, it hides the fields.

## Set up

1. Create the app with `blood new app`.
2. Follow [Install](../README.md#install). The grants go inside `Package { ... }`, before you run `blood pkg add`, or it refuses.
3. To read the API key from the shell or a `.env` file, add dotenv.

```sh
blood pkg add github:oieduardorabelo/blood-dotenv@v0.0.5 --name dotenv --caps Env,Fs
```

4. Put `OPENROUTER_API_KEY` and `OPENROUTER_MODEL_ID` in `.env`, and keep that file out of Git. The programs below need both, except `offline` and `models`.
5. Run `blood check` after each change, then `blood run app.main`. Arguments go after `--`, and `std.os.args()` reads them.
6. Run `blood test -k TEXT` for only your tests. Plain `blood test` also runs the SDK's.
7. Ignore `blood lint` advice about `openrouter.*`, `http.*` or `tls.*`. It is not your code.

## Start from a program

Each file is complete and compiles. Copy it and change the `namespace` to your app's name.

| Task | Program |
| --- | --- |
| Ask one question | [chat](../examples/chat/main.blood) |
| Show text as it arrives | [stream](../examples/stream/main.blood) |
| Keep a conversation, streamed, with a helper function | [conversation](../examples/conversation/main.blood) |
| Get JSON as a struct | [json](../examples/json/main.blood) |
| Let the model call functions | [tools](../examples/tools/main.blood) |
| Send an image | [image](../examples/image/main.blood) |
| Stop a request | [cancel](../examples/cancel/main.blood) |
| Test without network or key, with a `test` block | [offline](../examples/offline/main.blood) |
| List models, no key needed | [models](../examples/models/main.blood) |

## Find a call

| Task | Call | Guide |
| --- | --- | --- |
| Chat, one reply | `client.chat` | [chat](chat.md) |
| Chat, streamed | `client.stream` | [chat](chat.md) |
| Responses API | `client.respond`, `client.stream_response` | [responses](responses.md) |
| Embed text | `client.embed` | [api](api.md) |
| Rank documents | `client.rerank` | [api](api.md) |
| Classify or score text | `client.decide` | [api](api.md) |
| Make an image | `client.generate_image` | [media](media.md) |
| Text to speech, speech to text | `client.speak`, `client.transcribe` | [media](media.md) |
| Make a video | `client.create_video`, then `client.get_video` | [media](media.md) |
| Upload a file | `client.upload_file` | [media](media.md) |
| Many requests, cheaper and slower | `client.create_batch` | [media](media.md) |
| Keys, workspaces and other account calls | `client.list_keys` and more | [management](management.md) |

## Rules that are easy to miss

- Wrap `main` in `provide { std.sys.Host, openrouter.Http } { ... }`. Without it, nothing can reach the network.
- A function that calls the SDK needs `needs { openrouter.Transport, std.sys.Clock } fails { openrouter.Error }`, in that order. Add `std.sys.Stdio` at the end if it prints.
- Optional fields take `.Some(value)`, for example `chat.max_tokens = .Some(100)`.
- `reply.text()` returns an `Option`. Use `reply.text() ?? ""`.
- The SDK does not remember a conversation. Add each answer with `chat.assistant(text)`.
- A stream callback returns `true` to continue and `false` to stop.
- Catch errors in `main` and print `e.message()`. An uncaught error prints the response body and headers.
- `match (try call())` works for one error type only. Keep SDK work in a function that fails with only `openrouter.Error`, like the examples do. `dotenv.Error` has no `message()`.
- In a stream callback, `?` does not work. Print with `try std.sys.Stdio.write_out(text)`. `eprintln` adds a line break to each piece.
- `Client.timeout_ms` covers the whole call, 60 seconds by default. Raise it for slow models.
- Retries are off by default. A retry can charge twice.
- Most calls cost money. While you test, use `openrouter/free` or the fake transport. Never put the key or the model ID in code.
