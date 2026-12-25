# Data plane API (`/api/v1/`)

The data plane is how an integrator's backend talks to an agent. A website widget in a visitor's browser uses the [widget routes](#website-widget-routes) instead. You send one user message and read the agent's turn back as an [AG-UI](https://docs.ag-ui.com) event stream. Any AG-UI HTTP client (`@ag-ui/client` `HttpAgent`) works unchanged.

Every path is under `{http.basePath}/api/v1/agents/{agent}`. `{agent}` is the agent's public id. A client that speaks OpenAI's protocol uses the [OpenAI-compatible routes](#openai-compatible-routes).

## Authentication

- **API keys only:** `Authorization: Bearer <key>`, with a project, org or personal key. There are no cookies and no CORS on these routes, so call them from your server, never from a browser.
- **Hidden agents:** an agent the key does not reach answers `404 AGT001`, the same as an agent that does not exist.
- **Scopes:** `POST …/runs` and `POST …/cancel` need `run:create`. The `GET`s need `run:read`. A missing scope answers `403 GEN007` with `meta.permission`.

## End users

A conversation belongs to one end user, called the actor.

- **Project and org keys:** name the actor with the `Oagent-User: <your user id>` header (`^[A-Za-z0-9._:@-]{1,128}$`).
- **Reserved prefixes:** `Oagent-User` values starting with `key:` or `person:` (any case) are refused with `400`; those prefixes name oagent's own actors.
- **Default actor:** without the header, the actor is the key itself.
- **Personal keys:** the actor is always the key's owner, and sending `Oagent-User` answers `403`.
- **Memory:** an agent remembers an `Oagent-User` only on a memory store created with `remember_api_users`, because any key of the project can name the same user; a personal key's owner is remembered on any store.
- **Binding:** a thread is bound to its first actor. Another actor asking for the same `threadId` gets `404 THR001`, exactly as if the thread did not exist.

## Endpoints

### `POST /runs`: run one turn

The body is AG-UI `RunAgentInput`:

```json
{ "threadId": "conv-42", "messages": [{ "id": "m1", "role": "user", "content": "hello" }] }
```

- **`threadId`:** your conversation key (`^[A-Za-z0-9._:@-]{1,128}$`). The first POST creates the thread.
- **`messages`:** only the **last** message is used, and it must be `role: user`. Its content is a string or text parts, at most 32 KiB. oagent keeps the history, so the earlier messages are ignored.
- **`resume`:** answers a pending approval; see [Approvals](#approvals). With a `resume`, `messages` is ignored and may be `[]`: send a new message in the next POST.
- **Other fields:** `runId`, `parentRunId`, `state`, `tools`, `context`, `forwardedProps` and `protocolVersion` are accepted and ignored.
- **Strictness:** any other top-level key answers `400`. The body is at most 64 KiB (`413`).
- **`Idempotency-Key: <key>` (optional):**
  - Retrying with the same key and body never starts a second turn.
  - If that turn is still running, the retry answers `409 RUN007` with `meta.run`.
  - If it has ended, the retry replays it as a short stream built from the stored messages.
  - The same key with another body answers `422 RUN008`.

The response is `200 text/event-stream`:

```text
id: 1
data: {"type":"RUN_STARTED","threadId":"conv-42","runId":"Rn5Q8wYk2HhT3mVz7XcLp"}

id: 2
data: {"type":"TEXT_MESSAGE_START","messageId":"…","role":"assistant"}

: ping

id: 5
data: {"type":"RUN_FINISHED","threadId":"conv-42","runId":"Rn5Q8wYk2HhT3mVz7XcLp"}
```

- **Events:** `RUN_STARTED`, `TEXT_MESSAGE_START`/`CONTENT`/`END`, `TOOL_CALL_START`/`ARGS`/`END`, `TOOL_CALL_RESULT`, then `RUN_FINISHED` or `RUN_ERROR`.
- **Ids:** `threadId` is always your own key, and `runId` is the run's public id. A `messageId` is unique in its thread; threads stored by an earlier runtime can repeat ids across turns.
- **Heartbeat:** `: ping` comments keep the connection open, at least every 15 s.
- **The last event is sent only once the run is stored.** `RUN_ERROR` carries `{message, code}` and no `runId`. Its `code` is:
  - `awaiting_approval`: the run waits on an approval, but its interrupt could not be read; reload the thread.
  - `cancelled`: the run was cancelled.
  - `interrupted`: the runtime went away mid-turn. The run resumes on the next turn of the thread.
  - a run error code, such as `RUN004`.
  - `detached`: the stream ended before the run did. `GET …/runs/{run}` shows how it ended.
- **Disconnects:** dropping the connection does **not** stop the turn. Reload the thread with `GET …/messages`. The stream exists only on the oagent instance that took the POST, and reconnecting does not re-attach to it.

Errors before the stream starts:

| Status | Code     | When                                                                                             |
| ------ | -------- | ------------------------------------------------------------------------------------------------ |
| 409    | `AGT006` | the agent has no published version                                                               |
| 409    | `RUN007` | a turn is already running on this thread                                                         |
| 409    | `APR001` | the thread waits on an approval; answer it with `resume`, see `meta.approval`                    |
| 429    | `RUN002` | the project is at its run rate or concurrency cap, or a data-plane rate limit; see `Retry-After` |
| 503    | `RUN003` | no agent runtime is configured, or every turn slot is busy; see `Retry-After`                    |

None of these refusals stores your message, with one exception: a `503 RUN003` that comes after the message was stored means it will still run. Retry with the same `Idempotency-Key` to get its stream or its result, never a second turn.

### Approvals

A tool the agent marks as needing approval stops the run before the call. The stream then ends with an AG-UI interrupt outcome, and the thread waits:

```json
{
  "type": "RUN_FINISHED",
  "threadId": "conv-42",
  "runId": "Rn5Q8wYk2HhT3mVz7XcLp",
  "outcome": {
    "type": "interrupt",
    "interrupts": [
      {
        "id": "call_1",
        "reason": "tool_call",
        "toolCallId": "call_1",
        "message": "yasaku · record_expense\namount: 25000",
        "expiresAt": "2026-11-07T00:00:00Z",
        "responseSchema": { "type": "object", "properties": { "approved": { "type": "boolean" }, "text": { "type": "string" } }, "required": ["approved"] },
        "metadata": { "approval": "Ap4Q8wYk2HhT3mVz7XcLp" }
      }
    ]
  }
}
```

Answer it with the next `POST /runs` on the same thread, as the same end user, with a key that has `approval:decide`:

```json
{ "threadId": "conv-42", "messages": [], "resume": [{ "interruptId": "call_1", "status": "resolved", "payload": { "approved": true } }] }
```

- **Every open interrupt is answered once.** `status` is `resolved` with `payload {approved, text?}`, or `cancelled` (a reject). Keys are exact: any other payload key is an edit of the call and is refused.
- **One decision:** the approval is approved only if every answer approves; otherwise it is rejected with the first reject's `text`, which reaches the model.
- **The response streams the resumed run.** It ends like any run, or with another interrupt.
- **Unanswered approvals expire** (24 h for an API thread). The run then resumes with the expiry as the answer.

| Status | Code     | When                                                      |
| ------ | -------- | --------------------------------------------------------- |
| 400    | `APR004` | the `resume` misses an open interrupt; see `meta.missing` |
| 400    | `APR005` | a payload holds anything but `approved` and `text`        |
| 403    | `GEN007` | the key lacks `approval:decide`; see `meta.permission`    |
| 404    | `APR002` | the thread waits on no approval                           |
| 409    | `APR003` | the approval was already decided or expired               |

### `GET /runs/{run}`

Returns `{id, thread_id, status, attempt, usage:{input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, estimated}, cost_micros, error_code, started_at, ended_at}`. `cost_micros` is `null` when the run is unpriced. A run that waits on an approval also has `interrupts`, the same objects its stream ended with, so a reload can show the approval again. Once the approval is approved, rejected or expired they are gone.

### `POST /runs/{run}/cancel`

Answers `202` with the run.

- **A live run** stops at once, and its stream ends with `RUN_ERROR` `cancelled`. The partial reply is not stored: after a reload the thread holds the question alone.
- **A run that already ended** is returned as it is, so cancel is safe to retry.

### `GET /threads/{thread}/messages?after=<seq>&limit=<n>`

Lists messages oldest first, after `after` (default 0), `limit` at a time (default 50, at most 200).

- **Shape:** `{messages:[{seq, status, message}], next_after}`. `message` is the AG-UI message.
- **Paging:** pass `next_after` back as `after` to page.

## Errors

Every error is JSON: `{"code": "...", "message": "...", "request_id": "...", "meta": {...}}`, with `X-Request-Id` and `Cache-Control: no-store`.

## Limits

- **Project cap:** each POST that starts a turn counts once against the project's `run.maxPerMinutePerProject`.
- **`rateLimit.dataPlane`** (on by default): every call counts per client IP (`perIPPerMinute`), then per API key (`perKeyPerMinute`). Behind a proxy, set `http.trustedProxyHops`, or `http.clientIPHeader` when the edge overwrites a client IP header.

## OpenAI-compatible routes

For a client that already speaks OpenAI Chat Completions. The base URL is `{http.basePath}/api/v1/openai`, and the API key is an oagent key. The rules under [Authentication](#authentication), [End users](#end-users) and [Limits](#limits) apply, and there are no CORS headers.

```js
const client = new OpenAI({ apiKey: process.env.OAGENT_KEY, baseURL: 'https://oagent.example.com/api/v1/openai' });
await client.chat.completions.create({ model: '<agent public id>', messages: [{ role: 'user', content: 'hello' }] });
```

| Route                    | Scope        | Answer                                                             |
| ------------------------ | ------------ | ------------------------------------------------------------------ |
| `GET /models`            | `run:create` | the published agents the key reaches; each `id` is a `model` value |
| `POST /chat/completions` | `run:create` | one turn, whole or streamed (`stream: true`)                       |

An agent out of the key's reach and one that does not exist both answer `404 AGT001`. An agent with no published version answers `409 AGT006`.

### Messages

- **Stateless:** send the whole conversation each time. Each request runs on its own thread, deleted after 30 idle days.
- **The last `user` message is the question.** Earlier `user` and `assistant` text is the history. Only the newest 40 messages are used.
- **`system` and `developer` messages** reach the agent as labelled context with the question. They do not replace or add to the agent's instructions. With the question they must fit in 32 KiB.
- **Context tags:** `<context` in your text is sent to the agent as `&lt;context`, so no message can pose as the labelled block.
- **Content** is a string or text parts, at most 32 KiB a message. The body is at most 64 KiB (`413`).
- **The actor** is named by `Oagent-User` only. `user` and `safety_identifier` are ignored.
- **No long-term memory** is read or written on these requests.

### Fields

These are refused with `400 GEN004`, and `param` names the field:

- `tools` and `functions`, and `tool_choice` or `function_call` other than `none` or `auto`.
- `tool` and `function` messages, and `tool_calls` in an `assistant` message.
- Image, audio and file parts.
- `n` above 1, `logprobs`, `top_logprobs`.
- `response_format` other than `text`, `audio`, and `modalities` other than text.
- The `Idempotency-Key` header. A repeat would run the agent's tools again.

These are accepted and have no effect. Every field not listed above is ignored too.

| Field                                 | What ignoring it means                                              |
| ------------------------------------- | ------------------------------------------------------------------- |
| `max_tokens`, `max_completion_tokens` | the answer is not capped or cut at your number                      |
| `stop`                                | generation does not stop at your sequences; they can appear in text |
| `temperature`, `top_p`, `seed`        | the agent's version sets sampling; answers are not reproducible     |
| `presence_penalty`                    | repetition is not adjusted                                          |
| `frequency_penalty`, `logit_bias`     | token choice is not adjusted                                        |
| `reasoning_effort`                    | the agent's model runs with its own settings                        |
| `user`, `safety_identifier`           | neither names the actor; use `Oagent-User`                          |
| `store`, `metadata`                   | nothing extra is kept or tagged                                     |

### Answers

- **`Oagent-Run-Id`** holds the run's public id, to find the run in the console. `id` is `chatcmpl-<run id>`.
- **Server-side tools are not shown:** no names, arguments or results. Only the agent's text is sent.
- **`finish_reason`** is `stop`, or `length` when the run hit one of its limits.
- **`usage`** counts the turn's model tokens. A streamed request gets it with `stream_options.include_usage`.

### Errors and retries

Errors use OpenAI's shape, `{"error": {"message", "type", "param", "code"}}`, with oagent's code in `code`.

- **`409` and `5xx` without `Retry-After`** carry `x-should-retry: false`. A `429` or a `503` with `Retry-After` is safe to retry.
- **After a run starts** every answer carries `x-should-retry: false`, so an OpenAI SDK does not run the agent's tools a second time. Do not retry these yourself without checking what the run did.
- **A failed run** answers `500 RUN006`.
- **A run that needs approval** is cancelled and answers `422 APR001`. No approver is asked.
- **A stream that already sent text or a ping** has status `200`, so a failure or an approval arrives as an `error` event with the same `code`, not as `500` or `422`. No `[DONE]` follows.
- **Disconnecting cancels the run.** A run interrupted by a restart fails and is not resumed.

## Website widget routes

A widget's browser code calls these. `{widget}` is the widget's public id.

| Route                                                                                       | Credential                              | Notes                                                                                                                                                                           |
| ------------------------------------------------------------------------------------------- | --------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `GET {basePath}/api/v1/widget/{widget}/config`                                              | none                                    | `{enabled, anonymous, signed, config}`; a switched-off widget answers only `{"enabled": false}`. Cached 60 s, with an `ETag`                                                    |
| `POST …/widget/{widget}/sessions`                                                           | a listed `Origin`, or an embed ticket   | Body `{visitor?, actor?, ticket?}`, at most 4 KiB. Answers `{token, expires_in, visitor, epoch, identity}` for an anonymous visitor; send `visitor` back to keep the same chats |
| `GET …/widget/{widget}/session`                                                             | `Authorization: Bearer <session token>` | Answers `{epoch, identity}` for the token's visitor. Issues no token and writes nothing                                                                                         |
| `POST …/widget/{widget}/logout`                                                             | session token, or `{visitor}`           | `204`. Ends the anonymous visitor secret and cancels the visitor's running turns                                                                                                |
| `POST {basePath}/api/v1/widget-tokens`                                                      | API key with `widget:mint`              | Called by your backend. Body `{widget, user}`; answers `{token, expires_in}` for a user you signed in. Personal keys are refused                                                |
| `…/widget/{widget}/runs`, `/runs/{run}`, `/runs/{run}/cancel`, `/threads/{thread}/messages` | `Authorization: Bearer <session token>` | The routes above, for one visitor's own chats on one widget                                                                                                                     |

- **CORS:** the `…/widget/` routes allow any origin, without cookies. The origin list is checked when a session is minted. `widget-tokens` has no CORS.
- **Tokens** last 15 minutes. Signing needs `http.stateSecret`; without a usable one every session is refused.
- **`epoch` and `identity`:** `identity` is an opaque name for one visitor on one widget, the same across token renewals and ended sessions. `epoch` rises when the widget's sessions are ended. A client that keeps chats on the device keys them by `identity`, and drops them from the screen when it changes.
- **Refusals** to mint about the widget itself (unknown, out of the key's reach, off, the visitor kind off, unlisted origin) all answer the same `404`. A site that is not on the widget's origin list gets this `404`. To see why:
  - the server log has one `widget: session refused` line at info level per refusal, with `widget` (the public id), `reason` and, for `origin`, the `origin` sent;
  - the counter `widget.sessions_refused` counts them by `reason`: `unconfigured`, `unknown`, `unreachable`, `disabled`, `anonymous_off`, `signed_off`, `origin`.
- **Unknown or off:** `config` answers `404` for an unknown widget and `{"enabled": false}` for a switched-off one. This is the one place the two differ; `logout` answers `204` for both.
- **Signed-in users** may answer approvals; anonymous visitors may not. An anonymous visitor's run that needs one ends its stream with `RUN_ERROR` code `awaiting_approval` and shows no `interrupts`.
- **Body:** a `POST …/runs` may hold the whole history, up to 1 MiB. Only the last message is read: its text at most 32 KiB, its `id` at most 128 bytes. `threadId`, `Idempotency-Key` and the actor are at most 128 characters too.
- **Tools** show only a state and the tool's visitor label, never a name, arguments, result or error:
  - `TOOL_CALL_START.toolCallName` is the running label, or `""` without one.
  - No `TOOL_CALL_ARGS` is sent. `TOOL_CALL_END` holds only the call id.
  - `TOOL_CALL_RESULT.content` is the JSON string `{"state":"done"|"failed"|"declined","label":"…"}`. `label` is the done label, or `""` without one; a failed or declined call always has `""`. `declined` is a call a person refused without a note of their own.
  - In stored messages, `function.name` is the running label, `arguments` is `""` and a tool message's `content` is the same JSON string.
  - The server sends no text of its own for a tool: the widget words each state.
- **Cards:** a tool whose grant has a `card` also shows the values that card maps, and nothing else of the result.
  - The stream and a replay send an `ACTIVITY_SNAPSHOT` after the call's result: `messageId` `card_<call id>`, `activityType` `a2ui-surface`, `replace` true.
  - `content` is `{toolCallId, fallback, a2ui_operations}`: one A2UI v1.0 `createSurface` with `catalogId` `urn:oagent:cards:v1` and a `root` component `DetailCard`, `ListCard` or `TableCard`. Values are strings; a number keeps the digits the tool sent.
  - In stored messages the same `content` is the tool message's `card`.
  - The card comes from the agent version the run used. Deleting an MCP server also removes its cards from past chats, like its labels.
  - A mapped value that is missing, `null`, of another type or an exponent number is left out. In a `json` content block the database writes an exponent number out, so history can show what the live stream left out. A list or table keeps the row with an empty cell. A link that is missing, or not `https` to a listed host, is left out.
  - No card: a failed call, a result that is not one JSON object or array, a result over 64 KiB, a `rows` path that is not an array, or no mapped value at all.
  - Caps: 12 fields, 2 links, 200 characters a value. Rows past 20 are cut; `more` says how many.
  - An anonymous visitor sees cards only of tools open to visitors.
- **Ids:** a model provider may build a tool call id from the tool's name, so these routes send a digest of each call id and of each message id except the visitor's own. A call id is the same in the live stream, a replay, history and an approval's interrupt; answer an approval with the `interruptId` you were sent. `/api/v1/agents` sends the ids as they are.
- **Approvals are the one exception:** when an agent has tools that need approval, signed-in visitors see that tool's name and arguments, in the approval's interrupt at the end of the stream and in `GET run` while the run waits.
- **Errors in a stream:** `RUN_ERROR` keeps only the codes `cancelled`, `interrupted`, `awaiting_approval` and `detached`.
- **Run view:** `{id, thread_id, status, started_at, ended_at, interrupts}`, with no usage, cost or error code.
- **Limits** are always on, per client IP, per widget and per visitor. An anonymous turn also counts against the widget's daily cap (`429`, with `Retry-After`). A widget created with anonymous visitors and no `daily_run_cap` takes the recommended one. An update replaces every setting, so with anonymous visitors it has to send the cap.

Know what each credential does:

- Logging out a signed-in visitor cancels their runs, but their session token still works until it expires, at most 15 minutes: it can still read their chats and start new turns. The site must also stop minting.
- A visitor secret has no expiry. It works until logout or until the widget's sessions are ended.
- A logout with only a secret that never chatted stores nothing. Send the session token and the secret together: a token always ends its visitor, and a secret for another visitor is then ignored.
- A turn already being accepted at the instant of a logout may still run; its visitor can no longer read it.
- A key with `widget:mint` can act as any user id on the widgets it reaches. Keep it on a server only.
- The origin list limits which sites browsers may use. It proves nothing about who calls.
- A signed-in visitor is admitted from any origin: your own server vouches for them when it mints the token.

## Putting the widget on a site

`{origin}` is where oagent is served, with any base path. `{key}` is the widget's public id. With `widget.embedHost` set, the snippets below use the embed host. Your server still calls `POST {basePath}/api/v1/widget-tokens` on the main host: the embed host does not serve it.

| Form             | Snippet                                                                                     |
| ---------------- | ------------------------------------------------------------------------------------------- |
| Script           | `<script async src="{origin}/widget/v1/loader.js" data-key="{key}"></script>`               |
| Iframe by loader | the same, with `data-form="iframe"`                                                         |
| In an element    | the same, with `data-target="#chat"`                                                        |
| Signed-in users  | the same without `async`, with `data-manual`, then `window.oagentWidget.init({ getToken })` |
| Page iframe      | `<iframe src="{origin}/embed/{key}" title="Chat" width="100%" height="640"></iframe>`       |
| Direct link      | `{origin}/embed/{key}`: needs the widget's direct link switch and `widget.embedHost`        |

- The page iframe and the direct link chat anonymously. The script and the iframe by loader also chat as signed-in users.
- **`init`** shows one chat for each element; a second call returns the first one. A `target` that matches no element shows no chat and logs an error to the console: it never falls back to a floating chat.
- **`data-manual`:** the loader starts nothing. Calls made before the bundle has loaded are queued; if it does not load, the `error` event fires and the console says why.
- **`data-api`** names another server for the loader to use: https, or http on localhost.
- **A separate host for the two script files:** the loader takes the bundle from the folder it came from, so `loader.js` and `inline.js` can be served from another host, and the tag then needs `data-api`. With `widget.scriptURL` set to that loader's address, the console's snippets use it as `src` and add `data-api="{origin}"`, and `http.baseURL` has to be https, or http on localhost.
- **A host page with a Content Security Policy** allows `{origin}` in `script-src` and `connect-src` for the script, or in `script-src` and `frame-src` for the iframe by loader. With a separate script host, `script-src` names that host instead, and `connect-src` or `frame-src` still names `{origin}`. The loader passes its own `nonce` on to the bundle.

The server side:

- `GET /widget/v1/loader.js` is cached for 5 minutes and `inline.js?v=<hash>` for a year, with any origin allowed.
- `GET /embed/{key}` is not cached, and only the widget's sites may frame it: an empty list allows none. Opened on its own it answers `403` without the direct link. In cloud mode it answers `403` until `widget.embedHost` is set. A browser that sends no `Sec-Fetch-Dest` (Safari before 16.4) gets `403` too, unless the direct link is on.
- With `widget.embedHost` set, that host serves only `/embed/`, `/widget/` and `/api/v1/widget/`, and no other host serves `/embed/`.
- The page holds a ticket that opens anonymous sessions for 12 hours. It reloads itself in the last hour, while no reply is running, and keeps the draft.
- A loader and a bundle or page one release apart work together: `init` and the frame's messages only gain fields, and each side ignores what it does not know.

**Cards** (tool results with a `card` grant):

- The chat draws them under their call, the same from the live stream and from history.
- Dates, numbers and money follow the chat's locale and the visitor's time zone. A number past 15 digits is shown as sent.
- Links open in a new tab and show their host. A wide table scrolls inside its card.
- A card of an unknown catalog, version or component shows its `fallback` as plain text.

## Example

```sh
curl -N "$OAGENT/api/v1/agents/$AGENT/runs" \
  -H "Authorization: Bearer $OAGENT_KEY" -H "Oagent-User: alice" -H "Content-Type: application/json" \
  -d '{"threadId":"conv-42","messages":[{"id":"m1","role":"user","content":"hello"}]}'
```
