# Media, files and batches

Every call takes a `Client` and fails with `openrouter.Error`. Most of these calls cost money. Models, sizes, voices and prices differ, so list the models first. Raise `client.timeout_ms` for slow models and large files.

| Method | Returns |
| --- | --- |
| `client.generate_image(request)?` | `Images`, as base64 data or URLs |
| `client.speak(request)?` | `Speech` with the whole audio file |
| `client.stream_speech(request) { part => ... }?` | Headers. Audio goes to the callback as it arrives |
| `client.transcribe(request)?` | `Transcription` |
| `client.create_image_job(request, key)?`, `client.get_image_job(id)?` | `ImageJob` |
| `client.create_speech_job(request, key)?`, `client.get_speech_job(id)?` | `SpeechJob` |
| `client.create_video(request)?`, `client.get_video(id)?` | `VideoJob` |
| `client.download_video(id, 0) { part => ... }?` | Headers. The video goes to the callback |
| `client.upload_file(name, bytes)?`, `client.get_file(id)?` | `FileInfo` |
| `client.download_file(id) { part => ... }?` | Headers. The file goes to the callback |
| `client.list_files("")?`, `client.get_storage_usage()?` | One page of files, storage used |
| `client.delete_file(id)?` | Nothing |
| `client.create_batch(batch)?`, `client.get_batch(id)?`, `client.cancel_batch(id)?` | `Batch` |
| `client.list_batches("")?`, `client.get_batch_results(id, "")?` | One page |
| `client.delete_batch(id)?` | Nothing |
| `client.list_image_models()?`, also `speech`, `transcription` and `video` | `MediaModels` |

`get_speech_model(id)` and `get_transcription_model(id)` add each provider's limits. `list_image_endpoints(id)` also has prices.

Set routing with `MediaProvider` for speech, transcription and video, and `ImageProvider` for images. OpenRouter has no price limit for these calls, so check prices first.

Return true from a callback to go on, or false to stop. The SDK never retries once the first part has arrived.

## Pick a model

```blood
for model in client.list_image_models()?.data {
    std.sys.Stdio.eprintln("${model.id}: ${model.options("size")}")
}
```

`options(name)` lists the allowed values of a request field, such as `size`, `voice` or `duration`. `parameter(name)` also gives `min` and `max`. Video models have prices in `pricing_skus`. For other models, read `pricing` from `client.get_model(id)?`.

## Images

```blood
let result = client.generate_image(openrouter.ImageRequest { model, prompt: "A red bicycle", size: "1024x1024" })?
let bytes = result.data[0].bytes()?
std.sys.Fs.write("bicycle.png", bytes)?
```

`bytes()` fails with `Decode` when the reply has a URL and no data. Put URLs or data URIs in `references` to edit an image.

## Speech and transcription

```blood
let speech = client.speak(openrouter.SpeechRequest { model, input: "Hello", voice, response_format: "mp3" })?
let result = client.transcribe(openrouter.TranscriptionRequest {
    model: listener
    audio: .Data { bytes: speech.audio, format: "mp3" }
})?
std.sys.Stdio.eprintln(result.text)
```

Use `.File { filename, bytes }` to send a file as it is, which is about a quarter smaller than `Data`. Use `.Link { url }` for audio on the web. Set `verbose` for duration, segments and words, and `diarize` to label speakers.

## Image and speech jobs

Jobs take the same request as the direct call and return at once. Poll like a video below. When the state is `Completed`, download the file from `urls` for images or `url` for speech before `expires_at`. The links work without a key, so treat them as secrets. Pass a unique idempotency key when you use retries, or `""`. OpenRouter refuses jobs for accounts or requests with zero data retention.

## Video

Videos run in the background. Create a job, then poll it.

```blood
let job = client.create_video(openrouter.VideoRequest { model, prompt: "Waves at sunset", duration: .Some(4) })?
while job.state() is .Running {
    std.sys.Clock.sleep(std.time.millis(10000))
    job = client.get_video(job.id)?
}
if job.state() is .Completed {
    let video = std.bytes.Bytes.new()
    let _ = client.download_video(job.id, 0) { part => video.push_bytes(part); true }?
}
```

| `state()` | Raw `status` |
| --- | --- |
| `Running` | `pending`, `in_progress`, and for batches `validating`, `finalizing`, `cancelling` |
| `Completed` | `completed` |
| `Failed` | `failed`, `cancelled`, `expired` |
| `Unknown` | Anything else. Read `status` before you poll again |

Some models need an image in `first_frame`. Set `idempotency_key` when you use retries, so one request cannot start two paid jobs.

## Files

```blood
let file = client.upload_file("report.pdf", bytes)?
```

The limit is 100 MB. You cannot download a file when `downloadable` is false, which is usual for uploads. Pass `file.id` as `FileInput.file_id` in a chat. To read all pages, pass `cursor` back to `list_files` while `has_more` is true.

## Batches

A batch sends many requests to one model and can take up to 24 hours.

```blood
let batch = openrouter.BatchRequest { model: model.clone() }
batch.chat("earth", openrouter.Chat.prompt(model, "Describe Earth."))?
batch.chat("mars", openrouter.Chat.prompt(model, "Describe Mars."))?
let job = client.create_batch(batch)?
```

Poll `get_batch` until `state()` is no longer `Running`, then read the results.

```blood
for item in client.get_batch_results(job.id, "")?.data {
    let reply = item.completion()?
    std.sys.Stdio.eprintln("${item.custom_id}: ${reply.text() ?? ""}")
}
```

Match results by `custom_id`, which must be unique. For other endpoints set `endpoint` and push a `BatchItem` with the JSON body. `cancel_batch` does not refund requests that already ran.

## Not supported yet

Partial images while one is generated, batch input from a URI, and webhook signature checks. Uploads and JSON replies are held in memory.
