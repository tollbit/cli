---
name: tollbit-agent-function-dev
version: {{ .Version }}
description: Explain, build, release and operate TollBit agent functions. Trigger when the user asks what agent functions are, or wants to build or change an agent function service, its OpenAPI document, its TollBit auth token handling or its skill document, release a first version or ship a new one, put a function on a site, pause, unstake or archive it, or find out why agents can't see or call it.
---

# TollBit agent functions dev

Use this skill to explain agent functions to the user, and to build, release and run one. To find and call agent functions that already exist, use the `tollbit-cli` skill.

## What the user asks, and where to go

Find the user's request in this table and go to that section. Read the sections under "How a function fits together" first if agent functions are new to you.

| The user asks | Go to |
|---|---|
| What is an agent function? Why would I build one? | [What agent functions are](#what-agent-functions-are), [Why build agent functions](#why-build-agent-functions) |
| How does it work? What do I have to build? | [How a function fits together](#how-a-function-fits-together), [What the owner builds](#what-the-owner-builds) |
| Build a new function. | [Build the service](#build-the-service), then [Release the first version](#release-the-first-version), then [Put it on a site](#put-it-on-a-site) |
| The service is built. Publish it. | [Release the first version](#release-the-first-version) |
| Validation or verification failed. | [If validation fails](#if-validation-fails), [If verification fails](#if-verification-fails) |
| Change or give up a version that is already submitted. | [Change a version after submitting it](#change-a-version-after-submitting-it) |
| Change an operation, an input, a price or the guidance of a live function. | [Ship a new version](#ship-a-new-version) |
| Fix a bug in the service without changing its OpenAPI document. | Deploy the fix. No new version is needed. |
| Put the function on a site. | [Put it on a site](#put-it-on-a-site) |
| Pause it, take it off a site, delete it, or bring it back. | [Take a function offline, or bring it back](#take-a-function-offline-or-bring-it-back) |
| Agents can't find it, or calls fail. | [When agents can't see or call the function](#when-agents-cant-see-or-call-the-function) |
| Browser clients fail but the CLI works. | [CORS](#cors) |
| Calls fail with `401`, `402` or `403`. | [Agents find it but the call fails](#agents-find-it-but-the-call-fails) |
| What state is my function in? | Run `tollbit dev functions get <function-slug>`, then see [Statuses](#statuses) |
| Which command does this? | [Commands](#commands) |

Three rules hold in every section:

- **Check before you act on something permanent.** `unstake`, `release`, `withdraw` and `draft-version --replace` cannot be undone. `archive` removes every stake for good, even though `unarchive` brings the function back. Confirm with the user first.
- **Say what changed for agents.** After each step, tell the user what agents can now find or call, and what they still cannot.
- **Stop at what the owner cannot fix.** If a function is suspended, tell the user. Only a TollBit admin can unsuspend it.

## What agent functions are

Agent functions are targeted HTTP services or functions that agents can discover and call through TollBit while saving money on token usage. They are useful when your service can perform a task directly. Instead of loading large amounts of content into context, the agent can call a focused capability and get back the result it needs. A well-designed agent function gives the agent a narrow operation, a machine-readable OpenAPI contract, and agent-facing usage guidance so it can invoke the capability reliably, with lower latency and lower token cost.

## Why build agent functions

There are two reasons to build an agent function, and one function can serve both:

1. **Make common tasks cheaper and easier for you and your users.** Offer the things your users' agents do most often on your site as a service. The agent gets its answer in one call and spends fewer tokens, and your site gets less crawling and fewer page interactions. The function doesn't have to charge anything.
2. **Sell a service that agents can easily reach.** Offer a paid capability that any agent can find and call, and get paid each time one does.

## How a function fits together

Three systems take part in a call: the client the agent uses, TollBit, and your service. TollBit tells agents which functions a site has and authorizes each call. Your service does the work. Agents call from several clients: the CLI, the TollBit MCP server, WebMCP, and a browser on a site's TollBit subdomain, such as `tollbit.example.com`. Your service gets the same request from all of them.

### What a stake is

A stake lists a function on one property, a site hostname such as `example.com`. An agent only sees the functions staked to the property it is working on. A function with no stake can't be found anywhere.

### How a call reaches your service

1. **Discover.** Through one of TollBit's clients, the agent asks which functions are on a property. TollBit returns only the functions staked to that property.
2. **Inspect.** The client reads the function's OpenAPI document and skill document through TollBit. It turns each operation into a command or tool and shows the agent its price.
3. **Mint.** The client asks TollBit for a TollBit auth token for one operation of the agent function. TollBit takes the price from the function's registered OpenAPI document. A token is good for one call and expires after five minutes.
4. **Call.** The client sends the request to your service, with the token and the property attached.
5. **Redeem.** Before doing any work, your service sends the token to TollBit in a server-to-server call and names the operation being called. TollBit confirms the token is good for that operation and moves the money. A call from the owner's own organization, or to a free operation, moves none.
6. **Respond.** Your service does the work and returns the result, which the client hands to the agent.

## What the owner builds

The owner builds one HTTP service with four things in it:

- **Operations** that do the work. Each one redeems a TollBit auth token before it runs, even when its price is zero.
- **An OpenAPI document** that describes the operations, their inputs and their prices. Each `operationId` becomes the command agents run.
- **A skill document** that tells agents when to use the function and which operation fits which task.
- **A health check.** TollBit calls it to check the status of the function.

The OpenAPI document, the skill document and the health check need no token.

The service doesn't register itself, release versions or manage stakes. The `tollbit dev functions` commands do that.

### Versions: live and pending

A version is one OpenAPI document of the function, named by its `info.version`. A function has two slots:

- **Live:** the version agents find and call.
- **Pending:** at most one version that isn't live yet. Only the owner's organization can find and call it.

A pending version passes validation, which is automated, then TollBit's verification, and then the owner releases it to make it live. [Version stages](#version-stages) lists each stage.

The live version keeps serving while the next one is pending. The pending version also has to be reachable, so the owner can test it and TollBit can check it. The service therefore serves both versions at once, each under its own URL.

### Version stages

| Stage | Means | Moved on by |
|---|---|---|
| `draft` | Being written, or sent back after failed checks | The owner submits it |
| `in_validation` | Automated checks are running | The checks pass or fail |
| `validated` | Passed the checks. The owner can call it. | The owner submits it for verification |
| `in_verification` | Waiting for TollBit's verification | TollBit verifies or rejects it |
| `verified` | Approved by TollBit | The owner releases it. A function's first version is released automatically. |
| `released` | The live version | The next version is released |
| `retired` | Was live and has been replaced | |
| `discarded` | Was pending and was withdrawn or replaced | |

A version number is never used twice in a function.

### Staking a function

Once a function has a live version, the owner stakes it to each property where agents should find it, with `tollbit dev functions stake` (see [Put it on a site](#put-it-on-a-site)).

- A function can be staked on properties the owner's organization owns.
- Stakes belong to the function, not to a version. Releasing a new version keeps them.
- Pausing a stake stops agents finding the function on that property only.

[When agents can't see or call the function](#when-agents-cant-see-or-call-the-function) lists everything that has to hold for agents to reach a staked function.

## Build the service

Build the service so it can serve several versions of the function at the same time. Every step below assumes that: each version has its own URL prefix, its own OpenAPI and skill documents, and its own RIDs (Resource IDs), and adding a version never means changing or taking down another.

Work through these in order.

### Design the operations

Design operations as small, explicit HTTP capabilities:

- Prefer one clear operation per capability.
- Keep inputs strongly typed through path parameters, query parameters or a JSON request body.
- Return JSON with documented fields.
- Trim and validate inputs before executing. Return `400` for invalid input, with a useful message.

Clients turn each operation into a command or tool mechanically, so design the operation for that:

- `operationId` becomes the command name after kebab-casing. For example, `getUserProfile` becomes `get-user-profile`.
- `operationId` values must be present, unique as written, and unique after kebab-casing.
- Do not use `skill` as an operation ID. It is reserved.
- Path parameters, query parameters and top-level JSON body fields become flags.
- Keep request bodies shallow where possible. Deeply nested shapes are harder for agents to call.
- Mark genuinely required inputs as required, so the client can fail before sending an incomplete request.
- Do not require custom headers for operation input. Clients send only TollBit's own headers, so required inputs travel in the path, the query or the JSON body.
- The agent already names a property when it calls. Do not make it pass the same URL again as an input unless the operation genuinely needs a different or more specific URL.

### Lay out the service for versions

Build the service to serve more than one version from the first day. A service that hard-codes one version has to be restructured for its second.

Each version gets its own URL prefix, with its own metadata endpoints and operations under it:

```text
/<function-slug>/v<info.version>/health
/<function-slug>/v<info.version>/openapi
/<function-slug>/v<info.version>/skill
/<function-slug>/v<info.version>/<operation-path>
```

`info.version` must be strict SemVer in `MAJOR.MINOR.PATCH` form, such as `1.2.3`. TollBit does not accept prerelease or build-metadata versions. For example, `info.version: 0.0.1` is served under `/v0.0.1`.

Rules for the layout:

- **Keep one list of the versions the service serves.** Each entry has that version's OpenAPI document, its skill document, and a handler for each `operationId`.
- **Derive everything else from `info.version`.** The URL prefix, `servers[0].url` and the expected RID of each operation all come from the version in that entry's OpenAPI document. Never write a version number into a handler, a route or a token check.
- **Share handlers between versions.** Two versions point at the same handler wherever the behaviour is the same. Write a new handler only for what changed.
- **Mount every version in the list.** Adding a version is then one new entry and its two documents. Removing one is deleting the entry.
- **Deploy all the versions together.** A deploy that adds a version keeps serving every version already in the list, at the same URLs.

A sketch, in no particular language:

```text
versions:
  1.0.0:  openapi/1.0.0.yaml   skill/1.0.0.md   searchDocuments -> search
  1.1.0:  openapi/1.1.0.yaml   skill/1.1.0.md   searchDocuments -> search
                                                summarize       -> summarize

for each version in versions:
  prefix = /<function-slug>/v<version>
  GET  prefix/health   -> health
  GET  prefix/openapi  -> that version's OpenAPI document, with servers[0].url set to prefix
  GET  prefix/skill    -> that version's skill document
  for each operation:
    prefix + path -> redeem token for <org-id>/<function-slug>/<version>/<operationId>, then its handler
```

Once a version is live, do not change its contract: the paths, inputs, responses and prices its OpenAPI document describes. A change to the contract is a new version. A fix that leaves the document as it is needs no new version.

### Metadata endpoints

Each version serves three metadata endpoints. They need no TollBit auth token and have no price.

| Endpoint | Purpose |
|---|---|
| `GET /health` | Liveness and readiness of this version. TollBit calls it to check the status of the function. |
| `GET /openapi` | The OpenAPI YAML for this version. |
| `GET /skill` | The function's skill document, as markdown. |

- Metadata endpoints must answer anonymous requests. TollBit may fetch them with `User-Agent: tollbot`. You may allowlist or log it, but do not require it.
- Serve `/openapi` publicly, but do not declare it under `paths` in the OpenAPI document. A declared path that isn't `/health` or `/skill` is treated as a capability operation.
- `servers[0].url` must be the URL that reaches this version from outside. How the service works that out depends on how it is hosted.
- If the hosting environment needs a container or process readiness probe, expose it separately from the versioned routes, for example `GET /health/ready`.
- Set `X-Robots-Tag: noindex, nofollow, noarchive` on the function's responses unless there is a specific reason not to.

### CORS

Some clients call the function from a browser. They run on pages of a site's TollBit subdomain, such as `https://tollbit.example.com`, and on `https://gateway.tollbit.com`. Before each call, the browser sends an `OPTIONS` preflight request and blocks any origin or request header the function does not allow. The CLI and the TollBit MCP server do not use CORS.

There are two ways to allow the origin. `Access-Control-Allow-Origin` holds `*` or one origin. It cannot hold a list or a pattern such as `https://tollbit.*`.

Whichever option you choose:

- Every operation's `Access-Control-Allow-Headers` must list `X-TollBit-Auth-Token`, `X-Tollbit-Access-Method`, `x-tollbit-property` and `Content-Type`. Browser clients may send any of them.
- Answer `OPTIONS` preflight requests without requiring the TollBit auth token. A preflight must never get `402`.
- The function does not need to read or act on `X-Tollbit-Access-Method`, only allow it.

#### Option 1: allow any origin

This is the simplest option. Send the same header on every response:

```text
Access-Control-Allow-Origin: *
```

Any page can then send requests to the function, but a call still needs a valid TollBit auth token. Browser clients send no cookies, so `*` is allowed.

#### Option 2: allow only TollBit's origins

This is the more secure option, and it needs code in the service. For each request:

1. Read the `Origin` request header.
2. Check whether it is `https://gateway.tollbit.com`, or any `https` origin whose host starts with `tollbit.`
3. If it matches, return that exact origin in `Access-Control-Allow-Origin` and add `Vary: Origin`.
4. If it does not match, leave `Access-Control-Allow-Origin` out.

`Vary: Origin` tells caches that the response differs by origin. Without it, a cached response for one origin can be served to another and be blocked.

#### Check the preflight

```bash
curl -si -X OPTIONS "https://<host>/<function-slug>/v<info.version>/<operation-path>" \
  -H "Origin: https://tollbit.example.com" \
  -H "Access-Control-Request-Method: POST" \
  -H "Access-Control-Request-Headers: x-tollbit-auth-token, x-tollbit-access-method, x-tollbit-property, content-type"
```

The response must have an `Access-Control-Allow-Headers` that allows all four headers. `Access-Control-Allow-Origin` must be `*` under option 1, or `https://tollbit.example.com` with `Vary: Origin` under option 2.

### Protect capability operations

Every capability operation receives a TollBit auth token in the `X-TollBit-Auth-Token` header, including operations whose price is zero. Before it does any work, the operation must:

1. Reject a missing token.
2. Decode the token's claims and check that `claims["payee"]["rid"]` is this operation's RID. [TollBit auth token claims](#tollbit-auth-token-claims) lists the other claims. The service may also verify the token's signature here (see [Verify a token locally](#verify-a-token-locally)). It does not have to, because TollBit verifies the token when it is redeemed.
3. Redeem the token with TollBit.
4. Run only if the redemption succeeded.

Do not execute any side effect before the token is redeemed.

Do not check the price in service code. The price lives in the OpenAPI document, and TollBit sets it on the token.

| Situation | Status |
|---|---|
| No token | `402 Payment Required` |
| Malformed or invalid token | `401` |
| Valid token for a different RID | `403` |
| The redemption does not succeed | See the table in [Redeem the token](#redeem-the-token) |
| No redemption URL is configured | A clear server configuration error, without running the operation |

#### The RID

A RID (Resource ID) names one operation of one version:

```text
<org-id>/<function-slug>/<info.version>/<operationId>
```

Build the RID in one place, from the version entry the route is mounted under (see [Lay out the service for versions](#lay-out-the-service-for-versions)). A token minted for version `1.0.0` must be refused by the `1.1.0` routes, and the other way round.

To see the RID that TollBit expects for one operation, run `scaffold-info` with `--operation-id` (see [Get the org ID and the redeem URL](#get-the-org-id-and-the-redeem-url)) and compare it with what the service builds.

#### Redeem the token

Send this request to the redeem URL:

```http
POST <redeem-url>
Content-Type: application/json
```

```json
{
  "token": "<X-TollBit-Auth-Token>",
  "rid": "<expected-rid>",
  "idempotencyKey": "<new-random-key-for-this-call>"
}
```

The request needs no credential other than the token in its body.

`idempotencyKey` is required, and can be up to 255 characters. It exists for network failures: if the redemption succeeds but the answer never arrives, the service can ask again with the same key and get that answer.

- Generate a new random key, such as a UUID, for each call the service receives.
- Reuse that key only when retrying the redemption for that same call.
- Do not derive the key from the token, and do not share one key between calls. A token pays for one call. If a caller sends the same token twice, the second call must carry a different key so that TollBit answers `409`. With the same key, TollBit would treat it as a retry and answer `redeemed` again, and the caller would get a second call for free.

A per-call key also refuses an honest retry that has lost its key, for example when the service restarts after redeeming. A caller can then, rarely, pay for a call it did not get. That is accepted: do not build anything to work around it.

The redemption succeeded only when the response is `200` and `status` is `redeemed`. On any other response the operation must not run.

```json
{
  "status": "redeemed",
  "settlement": "standard"
}
```

Errors come back as an HTTP error status with a problem-details JSON body.

| Response | Means | What the service does |
|---|---|---|
| `200` with `status: "redeemed"` | The token is redeemed. | Run the operation. |
| `202` with `status: "processing"` and `Retry-After` | An earlier redemption of this token is still in progress. | Wait for `Retry-After`, then retry with the same `idempotencyKey`. Return `503` if it never finishes. |
| `400` | The request is missing `token`, `rid` or `idempotencyKey`. | Return `500`, and fix the service. |
| `401` | The token is invalid or expired. | Return `401`. |
| `402` | The payer does not have enough balance. | Return `402`. |
| `403` | The token does not authorize this RID. | Return `403`. |
| `409` | The token was already redeemed by another call, under a different `idempotencyKey`. | Return `409`. |
| `5xx`, no answer, or an unexpected response | TollBit failed or could not be reached. | Retry with the same `idempotencyKey`, or return `502`. |

Retrying with the same `idempotencyKey` returns the stored answer of the first attempt and never charges twice. That is why the key belongs to one call and no other.

How often to retry is the service's choice. Three attempts is a reasonable default, waiting for `Retry-After` on a `202`. Never retry past the token's `exp`.

#### Get the org ID and the redeem URL

Do not guess or probe TollBit's paths. Get both from the CLI, using a local copy of the OpenAPI document:

```bash
tollbit dev functions scaffold-info <function-slug> --openapi-spec <path>
tollbit dev functions scaffold-info <function-slug> --openapi-spec <path> --operation-id <operationId>
tollbit dev functions scaffold-info <function-slug> --openapi-spec <path> --env
```

- The command prints the owning org ID, the redemption URL and the expected RID of each capability operation, including operations whose price is zero. The org ID is the organization the CLI is authorized for, and the version is the `info.version` in the file.
- `--env` prints the service's runtime environment variables, including `TOLLBIT_AGENT_FUNCTION_ORG_ID` and `TOLLBIT_AUTH_TOKEN_REDEEM_URL`. It does not print RIDs. The service builds those itself.
- Read the redemption URL from process or deployment configuration. Never accept it from a request.
- `scaffold-info` is a helper. It does not validate the OpenAPI document.

### Write the OpenAPI document

Write one OpenAPI document per version and serve it as YAML from that version's `/openapi`. Use OpenAPI `3.1.0`.

TollBit fetches the document from its URL when the version is registered. There is no file upload, so the service has to be hosted at a URL TollBit can reach before registering.

The document must have:

- `openapi: 3.1.0`
- `info.title`
- `info.version`, in strict SemVer
- `servers[0].url`, the externally reachable URL prefix of this version
- `paths` for `/health`, `/skill` and every capability operation, and not for `/openapi`
- At least one capability operation
- A stable `operationId` on every capability operation
- Parameters and request bodies that match what the service does
- Response schemas for successful responses and important errors
- `x-tollbit.price` on every capability operation

#### Price

A capability operation is an operation with `x-tollbit.price`. Set `priceMicros: 0` to make it free. Metadata endpoints must not have `x-tollbit.price`.

```yaml
x-tollbit:
  price:
    priceMicros: 100000 # integer greater than or equal to 0
    currency: USD # currently only USD
  lineItemDescription: Short billing description # optional, non-empty, max 256 chars
```

Do not use `pricing`, `amount`, `amountUsd` or `unit`. Unknown fields under `x-tollbit.price` are rejected.

#### Request headers

Every capability operation declares the token header as required, including free ones. Every declared operation, including `/health` and `/skill`, declares `x-tollbit-property` as optional. Metadata endpoints must not require the token header.

```yaml
parameters:
  - in: header
    name: X-TollBit-Auth-Token
    required: true
    schema:
      type: string
  - in: header
    name: x-tollbit-property
    required: false
    schema:
      type: string
```

`x-tollbit-property` carries the property the agent named when it called, such as `cnn.com`, or a URL such as `cnn.com/path/to/article`. Treat it as an opaque string: do not assume it is normalized, URL-encoded, lowercased or validated. The function may use it when useful. For example, a summarizer can treat `cnn.com/path/to/article` as the article to summarize. Local tests can omit it.

#### Descriptions and guidance

Use `summary` and `description` to say what an operation does. Use `x-guidance` for advice to the agent on how to use it well.

`x-guidance` is a text field in the OpenAPI document, like `x-tollbit.price`. It is not a request header, and nothing sends it to the service. It can be set in two places:

```yaml
info:
  title: Docs search
  version: 1.0.0
x-guidance: Use search before lookup when the user asks a broad question.
paths:
  /search:
    post:
      operationId: searchDocuments
      summary: Search the documentation
      x-guidance: Pass a short natural-language query. Long queries return worse results.
```

| Where it is set | What to put there | Where the CLI shows it | Limit |
|---|---|---|---|
| Top of the document | Context, warnings and patterns that span operations | The function's help, under its description | 8192 characters |
| On one operation | Notes on that operation: important parameters, and response or error details | That operation's help | 2048 characters |

TollBit rejects a document whose `x-guidance` is over the limit. Put multi-step workflows in the function's skill document instead of repeating them across operations.

### Write the function's /skill document

Serve a markdown skill document from each version's `/skill`, written for the agents that call the function.

Keep it short and about usage:

- YAML frontmatter delimited by `---`, with `name` and `description`.
- The function's name and purpose.
- When to use it.
- Which operation to call for each task.
- Required inputs and response fields.
- Any important limitations.

The body teaches the workflows and decisions an agent needs to use the function well. Do not include implementation details or raw `tollbit connect` syntax.

### Test

This is advice, not a requirement. If the project already has a test setup or a workflow, follow that and take from this list what fits.

It is good practice to have tests for these, because TollBit and agents depend on each one:

- `/health`, `/openapi` and `/skill` answer without a token, as success, YAML and markdown.
- `/openapi` renders the externally reachable `servers[0].url`.
- `/openapi` is served but is not declared under `paths`.
- `/skill` has `name` and `description` frontmatter.
- A capability operation rejects a missing token with `402`, a malformed token with `401`, and a token for the wrong RID with `403`.
- A capability operation redeems a valid token before it runs, and does not run when the redemption is rejected or TollBit is unavailable.
- Invalid input returns `400` with a useful message.
- Response bodies match the OpenAPI schemas.
- An `OPTIONS` preflight to an operation succeeds without a token and allows the four headers.
- Two versions are served side by side, and a token for one version's RID gets `403` from the other version's routes.

Before registering a version, check its OpenAPI document against [Write the OpenAPI document](#write-the-openapi-document).

## Release the first version

Before starting, the service must be deployed at a URL TollBit can reach, with the version's `/openapi` returning the document you intend to publish.

1. **Create the function.** This registers the slug and its first version as a `draft`. Nothing is checked yet.

   ```bash
   tollbit dev functions create <function-slug> --openapi-spec-url "https://<host>/<function-slug>/v1.0.0/openapi"
   ```

2. **Submit it for validation.** `submit` moves the version to `in_validation`, and TollBit then validates the document automatically.

   ```bash
   tollbit dev functions submit <function-slug> 1.0.0
   tollbit dev functions pending <function-slug>
   ```

   `pending` shows the result. The version becomes `validated`, or goes back to `draft` with errors (see [If validation fails](#if-validation-fails)).

3. **Call every operation of the validated version.**

   ```bash
   tollbit dev functions call-pending <property> <function-slug> 1.0.0 <operation> --help
   tollbit dev functions call-pending <property> <function-slug> 1.0.0 <operation> [--flag=value ...]
   ```

   See [Call the pending version](#call-the-pending-version).

4. **Submit it for verification.** Run `submit` a second time. The version moves to `in_verification` and can no longer be edited.

   ```bash
   tollbit dev functions submit <function-slug> 1.0.0
   ```

5. **Wait for verification.** It is automatic but can take a while. Check `pending` or `get` once. If the version is still `in_verification`, tell the user verification is pending and check again later. Do not poll in a loop. If the version is back at `validated`, see [If verification fails](#if-verification-fails).

6. **The version goes live.** A function's first version is released as soon as TollBit verifies it, with no `release` command. `get` shows it as the live version, `released`.

A live version is not yet visible to agents. They find the function only on properties where it is staked, so the next step is [Put it on a site](#put-it-on-a-site).

### If validation fails

The version goes back to `draft` and `get` prints the errors.

1. Fix the OpenAPI document and deploy it.
2. Run `update-draft` so TollBit fetches the document again.
3. Run `submit` again.

```bash
tollbit dev functions get <function-slug>
tollbit dev functions update-draft <function-slug> --openapi-spec-url "https://<host>/<function-slug>/v1.0.0/openapi"
tollbit dev functions submit <function-slug> 1.0.0
```

The version number can stay the same.

TollBit keeps its own copy of the OpenAPI document, taken when a command fetches `--openapi-spec-url`. Changing what `/openapi` returns does not change that copy. Only `update-draft` does.

### If verification fails

The version goes back to `validated`. Submitting the same document again will fail the same way, so the owner has to submit a corrected document.

The CLI does not yet show why verification failed. That part of TollBit is still being built, and this section will be updated when it is. Until then, tell the user that verification failed and that the reason is not available from the CLI.

1. Fix the OpenAPI document and deploy it.
2. Run `update-draft`. Validation starts again by itself, with no `submit`.
3. When it is `validated`, call the operations again, then run `submit` to send it for verification.

```bash
tollbit dev functions update-draft <function-slug> --openapi-spec-url "https://<host>/<function-slug>/v1.0.0/openapi"
tollbit dev functions pending <function-slug>
tollbit dev functions submit <function-slug> 1.0.0
```

The version number can stay the same (see [Change a version after submitting it](#change-a-version-after-submitting-it)).

### Call the pending version

`call-pending` calls one operation of the pending version through TollBit, the way an agent would call the live one.

- It works when the version is `validated` or later: `validated`, `in_verification` or `verified`. A `draft` or `in_validation` version is refused with `409 Conflict`.
- It only works for your own organization's function. The call is not charged, and the function needs no stake.
- `<property>` is required and is sent to the service as `x-tollbit-property`. Any hostname works.
- Put `--user-agent` before `<property>`. Everything after `<operation>` goes to the operation.
- The service receives a normal TollBit auth token and must redeem it as usual. Its RID carries the pending version, and its `settlement` is `waived`, or `none` for a free operation.

### Change a version after submitting it

What you can change depends on the version's stage:

| Stage | To change the OpenAPI document |
|---|---|
| `draft` | Run `update-draft`, then `submit` to start validation. |
| `in_validation`, `validated` | Run `update-draft`. Validation starts again by itself, with no `submit`. If it fails, the version goes back to `draft`. |
| `in_verification`, `verified` | The document is locked. Replace the version with a higher one using `draft-version --replace` (see [If a version is already pending](#if-a-version-is-already-pending)). Or wait: if verification fails, the version goes back to `validated` and `update-draft` works again. |

To give up a pending version, run `withdraw`. It works in `in_validation`, `validated`, `in_verification` and `verified`, not in `draft`. It discards the version for good and its number cannot be used again. It does not return the version to `draft`.

```bash
tollbit dev functions withdraw <function-slug> 1.0.0
```

### If a command answers 409 Conflict

`submit`, `withdraw`, `release` and `call-pending` name the pending version by its number. If that number is not the pending version, the command fails with `409 Conflict`, and prints the pending version when there is one.

Run `get` or `pending` to see what changed before doing anything else. Do not repeat the command with the other version number without checking. Someone else in the organization may have replaced the version.

## Ship a new version

A new version is needed whenever the OpenAPI document changes: an operation, an input, a response, a price or the guidance. A change to the service that leaves the document as it is needs no new version. Deploy it.

The examples take `1.0.0` as the live version and `1.1.0` as the new one.

| Step | `1.0.0` | `1.1.0` | Agents call |
|---|---|---|---|
| Both deployed | Live | Served, but TollBit does not know it yet | `1.0.0` |
| Drafted, validated, verified | Live | Pending. Only your organization can call it. | `1.0.0` |
| Released | Retired | Live | `1.1.0` |
| Old routes removed | Gone | Live | `1.1.0` |

1. **Add the version to the service.** Add an entry for `1.1.0` beside `1.0.0` in the service's list of versions, with its own OpenAPI and skill documents (see [Lay out the service for versions](#lay-out-the-service-for-versions)). Point operations that did not change at the handlers `1.0.0` already uses. Do not edit or remove anything `1.0.0` serves.

   The new `info.version` must be higher than every earlier version of the function, including ones that were withdrawn or replaced.

2. **Deploy both versions together.** Check that each one answers under its own prefix.

   ```bash
   curl -si "https://<host>/<function-slug>/v1.0.0/health"
   curl -si "https://<host>/<function-slug>/v1.1.0/health"
   ```

3. **Draft the new version.** It becomes the function's pending version, as a `draft`.

   ```bash
   tollbit dev functions draft-version <function-slug> --openapi-spec-url "https://<host>/<function-slug>/v1.1.0/openapi"
   ```

4. **Submit it for validation,** then check the result.

   ```bash
   tollbit dev functions submit <function-slug> 1.1.0
   tollbit dev functions pending <function-slug>
   ```

5. **Call every operation of the validated version.**

   ```bash
   tollbit dev functions call-pending <property> <function-slug> 1.1.0 <operation> [--flag=value ...]
   ```

6. **Submit it for verification,** and wait for it to reach `verified`.

   ```bash
   tollbit dev functions submit <function-slug> 1.1.0
   ```

7. **Release it.** Every later version waits at `verified` until the owner releases it.

   ```bash
   tollbit dev functions release <function-slug> 1.1.0
   ```

   `1.1.0` becomes the live version and `1.0.0` is `retired`. The function keeps its stakes, so every property it is staked on serves `1.1.0` from now on, with nothing to stake again.

8. **Remove the old version's routes,** in a later deploy. Leave them up for at least five minutes after the release. A token issued just before the release is for the old version and stays valid for 300 seconds.

Steps 4 to 6 work the same way as for a first version. See [If validation fails](#if-validation-fails), [If verification fails](#if-verification-fails), [Call the pending version](#call-the-pending-version) and [Change a version after submitting it](#change-a-version-after-submitting-it).

### If a version is already pending

`draft-version` fails while a version is pending, unless it names that version with `--replace`:

```bash
tollbit dev functions pending <function-slug>
tollbit dev functions draft-version <function-slug> --openapi-spec-url "https://<host>/<function-slug>/v1.2.0/openapi" --replace 1.1.0
```

- The replaced version is discarded for good, and its number cannot be used again.
- Check with the user before replacing a version you did not create.

### What to tell the user

- **Until the release, nothing changes for agents.** They keep finding and calling the live version, at its prices.
- **The release switches every staked property at once.** There is no per-property rollout.
- **A release cannot be undone.** A retired version never becomes live again. To go back, ship the old behavior as a new, higher version.
- **Ask before releasing.** Releasing changes what agents are charged and what they can call, so confirm with the user that the verified version is the one they want live.

## Put it on a site

Staking puts a function on one property, a site hostname such as `example.com`. Agents working on that property can then find and call it. See [What a stake is](#what-a-stake-is).

Before staking, check three things:

- **The function has a live version.** `get` shows it. A pending version is not enough, even a `verified` one.
- **The property belongs to the user's organization.** Staking it is free.
- **The function is not archived or suspended.** `get` shows both.

1. **Stake the function to the property.**

   ```bash
   tollbit dev functions stake <function-slug> --property example.com
   ```

   `--property` takes a hostname only, with no protocol, path, query or fragment. A stake covers one property. Run `stake` once for each property the function should be on.

2. **Check the stake.** Its status should be `active`.

   ```bash
   tollbit dev functions list-stakes <function-slug>
   ```

3. **Check it the way an agent would.** The function should be listed for the property, and its help should show the live version's operations and prices.

   ```bash
   tollbit functions --property example.com
   tollbit connect example.com <function-slug> --help
   ```

### Stake statuses

`stake`, `update-stake` and `list-stakes` print a status for each stake. Agents find the function on a property only while its stake there is `active`.

| Status | Means | To make it `active` |
|---|---|---|
| `active` | Agents on the property can find the function. | |
| `paused` | The owner paused the stake. Agents on the property cannot find the function. | `update-stake <function-slug> --property <hostname> --unpause` |
| `suspended` | A TollBit admin suspended the function. Shown by `list-stakes` in place of `active`. Nothing is delivered on any property. | Only a TollBit admin can unsuspend the function. |
| `deactivated` | The stake was removed with `unstake`. This is permanent. | Run `stake` again. It creates a new stake. |

### If staking fails

`stake` prints the status and the reason TollBit gave.

| Answer | Means | What to do |
|---|---|---|
| `400` | `--property` is not a valid hostname. | Pass a hostname only. |
| `403`, "can only be staked on properties your organization owns" | The property is not the organization's, or TollBit does not know the property. | Ask the user which organization owns the site, and whether the CLI is signed in to it. |
| `404`, "not found" | The slug is not one of the organization's functions. | Check the slug with `list`. |
| `409`, "is archived" | The function is archived. | `unarchive` it, then stake. |
| `409`, "must be verified before it can be staked" | The function has no live version, or a TollBit admin suspended it. | Run `get`. With no live version, finish [Release the first version](#release-the-first-version). If it is suspended, tell the user. Only a TollBit admin can unsuspend it. |
| `409`, "is already staked" | The function already has a stake on the property. | Run `list-stakes`. If the stake is `paused`, unpause it. |
| `502` | TollBit could not check who owns the property. | Try again later. |

### What to tell the user

- **Staking makes the function public on that site.** Any agent working on the property can find it and call it right away.
- **Paid operations start charging callers.** Each call is charged the operation's price in the live version.
- **A stake stays through new versions.** It only goes away when it is unstaked or the function is archived.

## Take a function offline, or bring it back

Every command here comes after `tollbit dev functions`.

| The user wants | Command | To bring it back |
|---|---|---|
| The function off one site for now | `update-stake <function-slug> --property <hostname> --paused` | `update-stake <function-slug> --property <hostname> --unpause` |
| The function off every site for now | `pause-stakes <function-slug>` | `--unpause` each stake. There is no unpause-all. |
| The function off one site for good | `unstake <function-slug> --property <hostname>` | `stake` again. It creates a new stake. |
| The function deleted | `archive <function-slug>` | `unarchive <function-slug>`, then `stake` each property again. |

### What each one stops

Pausing and unstaking take the function out of discovery on that property: agents no longer find it there. Some agents may still call it, because an agent that found the function earlier can keep calling.

To truly stop calls, archive the function. TollBit issues no tokens for an archived function, so every call fails.

### Pause

```bash
tollbit dev functions update-stake <function-slug> --property example.com --paused
tollbit dev functions pause-stakes <function-slug>
tollbit dev functions list-stakes <function-slug>
tollbit dev functions update-stake <function-slug> --property example.com --unpause
```

- `pause-stakes` prints the stakes it paused. Stakes that are already paused stay as they are.
- `list-stakes` shows a paused stake as `paused`.
- Unpause one property at a time.

### Unstake

```bash
tollbit dev functions unstake <function-slug> --property example.com
```

Unstaking is permanent. The stake becomes `deactivated` and cannot be unpaused or restored. Prefer pausing unless the user wants the function off the site for good.

### Archive

```bash
tollbit dev functions archive <function-slug>
```

Archiving is the closest an owner gets to deleting a function. Check with the user before archiving.

- Agents can no longer find the function or call it, on any property.
- **Every stake is removed for good.**
- The function's versions are kept. `get` and `list` show when it was archived.
- An archived function cannot change. `draft-version`, `update-draft`, `submit`, `withdraw`, `release`, `call-pending`, `stake`, `update-stake`, `unstake` and `pause-stakes` answer `409 Conflict` until it is unarchived. `get`, `list`, `pending` and `list-stakes` still work.

### Unarchive

```bash
tollbit dev functions unarchive <function-slug>
tollbit dev functions stake <function-slug> --property example.com
```

Unarchiving makes the function changeable again, with the live and pending versions it had. It brings no stakes back. Run `stake` for each property the function should be on (see [Put it on a site](#put-it-on-a-site)).

### If TollBit suspended the function

A TollBit admin suspends a function, and only a TollBit admin can unsuspend it. It is a decision a person at TollBit makes, for whatever reason they judge needs it. Nothing suspends a function automatically.

While a function is suspended:

- Agents cannot find it or call it, on any property.
- Its stakes stay as they are, and `list-stakes` shows `suspended` in place of `active`. They serve again when the function is unsuspended.
- No new stakes can be added.
- The owner can still work on the pending version and release it.

`get` and `list` show whether a function is suspended. Tell the user, and that they need to talk to TollBit.

### What to tell the user

- **Before pausing or unstaking:** agents stop finding the function on that site, but some may still call it. To truly stop calls, archive the function.
- **Before unstaking:** it cannot be undone, and pausing does the same job reversibly.
- **Before archiving:** every stake is removed for good. Unarchiving brings back the function but not its stakes.
- **After any of these:** the service is still deployed. Ask whether they want it taken down too.

## When agents can't see or call the function

Agents can find a function on a property only when all four of these hold:

| Check | Decided by | Where to see it |
|---|---|---|
| The function isn't archived | The owner, with `archive` and `unarchive` | `get`, `list` |
| The function isn't suspended | A TollBit admin only | `get`, `list` |
| The function has a live version | The owner, who releases a version after TollBit verifies it | `get`, `list` |
| The function's stake on that property is active | The owner, who stakes the property and can pause the stake | `list-stakes` |

The first three also decide whether agents can call it. A paused or removed stake only stops agents finding it (see [What each one stops](#what-each-one-stops)).

A function can be archived and suspended at the same time. Neither changes its versions.

First work out which problem it is. Run both as an agent would:

```bash
tollbit functions --property example.com
tollbit connect example.com <function-slug> <operation> [--flag=value ...]
```

- The function is missing from `tollbit functions`: see [Agents can't find it](#agents-cant-find-it).
- The function is listed but the call fails: see [Agents find it but the call fails](#agents-find-it-but-the-call-fails).

### Agents can't find it

Run `get` and read the `Status` line. It names the first thing that is stopping the function.

```bash
tollbit dev functions get <function-slug>
```

| Status | Means | What to do |
|---|---|---|
| `live` | A version is live and at least one stake is active. | The problem is this property. See below. |
| `not_staked` | A version is live but the function has no stake. | [Put it on a site](#put-it-on-a-site). |
| `not_serving` | A version is live and the function is staked, but no stake is active. | Run `list-stakes`. Unpause the `paused` stakes the user wants back. |
| `suspended` | A TollBit admin suspended the function. | Tell the user. Only a TollBit admin can unsuspend it. See [If TollBit suspended the function](#if-tollbit-suspended-the-function). |
| `archived` | The function is archived. | `unarchive` it, then `stake` each property again. |
| `ready_to_release` | No version is live. The pending version is `verified`. This is rare, because a first version normally goes live as soon as it is verified. | `release` it. |
| `in_review` | No version is live. The pending version is `in_verification`. | Wait for verification. |
| `staging` | No version is live. The pending version is `in_validation` or `validated`. | Continue [Release the first version](#release-the-first-version). |
| `draft` | No version is live. The pending version is a `draft`. | `submit` it. |
| `no_version` | The function has no live and no pending version. | Start one with `draft-version`. |

When the status is `live`, check the property:

1. **Run `list-stakes`.** The property must be listed, spelled exactly as agents use it, with status `active`. `www.example.com` and `example.com` are different properties.
2. **If the stake's status is not in [Stake statuses](#stake-statuses),** tell the user what it says. Do not try to fix it.
3. **If the stake is `active`,** check where the agent is looking. `tollbit functions` asks TollBit every time, so trust it. `tollbit connect <property> help` can show a list up to 30 minutes old.

### Agents find it but the call fails

Go by what the caller gets back.

| The caller gets | Likely cause | Where to look |
|---|---|---|
| An error before the service is reached | TollBit would not issue a token. The function was archived or suspended, or the caller asked for a version that is no longer live. | Run `get`. An agent holding an old version has to look the function up again. |
| `404` from the service | The live version's routes are not deployed, or the document's `servers[0].url` does not reach them. | [Lay out the service for versions](#lay-out-the-service-for-versions), [Metadata endpoints](#metadata-endpoints) |
| `402` | The service found no token: it is reading the wrong header, or something in front of it drops the header. Or TollBit answered the redemption with `402` because the payer does not have enough balance. TollBit does not check the balance when it issues the token. | [Protect capability operations](#protect-capability-operations), [Redeem the token](#redeem-the-token) |
| `401` | The token is malformed, or it expired before the service redeemed it. | [Redeem the token](#redeem-the-token) |
| `403` | The token's RID is not the one the service expects for this operation. This is common just after a release, when a handler still expects the old version's RID. | [The RID](#the-rid) |
| `502` or `503` | The service could not redeem the token. The redeem URL is wrong, or TollBit did not answer. | [Get the org ID and the redeem URL](#get-the-org-id-and-the-redeem-url) |
| A failure in a browser client while `tollbit connect` works | CORS. | [Check the preflight](#check-the-preflight) |
| A failure for agents while `call-pending` works | `call-pending` calls the pending version. Agents call the live one. | Compare the two versions with `get` and `pending`. |

If none of these fit, call the service directly to see whether it is up, then read its logs for the failing request.

```bash
curl -si "https://<host>/<function-slug>/v<live version>/health"
```

### What to tell the user

Say which of the four checks failed, who can change it, and what you did or need from them. If the function is suspended, or a stake shows a status you do not recognize, say so plainly and stop. Those are not the owner's to fix.

## Reference

### Commands

Every command comes after `tollbit dev functions`. Run any of them with `--help` for its flags.

Versions:

| Command | Does | See |
|---|---|---|
| `create <slug> --openapi-spec-url <url>` | Creates the function with its first version, as a `draft`. | [Release the first version](#release-the-first-version) |
| `draft-version <slug> --openapi-spec-url <url> [--replace <pending version>]` | Starts the next version as a `draft`. `--replace` discards the version that is pending. | [Ship a new version](#ship-a-new-version) |
| `update-draft <slug> --openapi-spec-url <url>` | Fetches the pending version's OpenAPI document again. Works while it is `draft`, `in_validation` or `validated`. | [Change a version after submitting it](#change-a-version-after-submitting-it) |
| `submit <slug> <version>` | From `draft`, starts validation. From `validated`, sends the version for verification. | [Release the first version](#release-the-first-version) |
| `pending <slug>` | Shows the pending version, its stage and its operations. | |
| `call-pending <property> <slug> <version> <operation> [--flag=value ...]` | Calls one operation of a pending version that is `validated` or later. Not charged. | [Call the pending version](#call-the-pending-version) |
| `withdraw <slug> <version>` | Discards the pending version. Not for a `draft`. | [Change a version after submitting it](#change-a-version-after-submitting-it) |
| `release <slug> <version>` | Makes the `verified` pending version the live one. | [Ship a new version](#ship-a-new-version) |

Stakes:

| Command | Does | See |
|---|---|---|
| `stake <slug> --property <hostname>` | Puts the function on one property. | [Put it on a site](#put-it-on-a-site) |
| `list-stakes <slug>` | Lists the function's stakes and their statuses. | [Stake statuses](#stake-statuses) |
| `update-stake <slug> --property <hostname> --paused` or `--unpause` | Pauses or unpauses one stake. | [Pause](#pause) |
| `pause-stakes <slug>` | Pauses every active stake of the function. | [Pause](#pause) |
| `unstake <slug> --property <hostname>` | Removes one stake for good. | [Unstake](#unstake) |

The function:

| Command | Does | See |
|---|---|---|
| `get <slug>` | Shows the function's status and its live and pending versions. | [Agents can't find it](#agents-cant-find-it) |
| `list` | Lists the organization's functions with their statuses. | |
| `archive <slug>` | Takes the function away from agents and removes every stake for good. | [Archive](#archive) |
| `unarchive <slug>` | Makes an archived function changeable again. Brings no stakes back. | [Unarchive](#unarchive) |
| `scaffold-info <slug> --openapi-spec <path> [--operation-id <operationId>] [--env]` | Prints the org ID, RIDs and redeem URL the service needs. Reads a local file and validates nothing. | [Get the org ID and the redeem URL](#get-the-org-id-and-the-redeem-url) |

### Statuses

Three different things have a status. Do not mix them up.

| Status of | Printed by | Listed in |
|---|---|---|
| A version (its stage) | `get`, `pending` | [Version stages](#version-stages) |
| A function | `get`, `list` | [Agents can't find it](#agents-cant-find-it) |
| A stake | `stake`, `update-stake`, `list-stakes` | [Stake statuses](#stake-statuses) |

### Limits

| What | Limit |
|---|---|
| `info.version` | Strict SemVer, `MAJOR.MINOR.PATCH`. Higher than every earlier version of the function. |
| OpenAPI document | 256 KiB |
| Root-level `x-guidance` | 8192 characters |
| Operation-level `x-guidance` | 2048 characters |
| TollBit auth token | Valid for 300 seconds after it is issued |
| Pending versions per function | One |

### TollBit auth token claims

The token is a JWT, signed with ES256. A synthetic example of its claims:

```json
{
  "iss": "https://gateway.tollbit.com/foundry",
  "aud": "<org-id>/<function-slug>",
  "sub": "<agent-id>",
  "iat": 1790000000,
  "nbf": 1789999940,
  "exp": 1790000300,
  "tbt": "tollbit-auth-token",
  "jti": "tat_<token-id>",
  "payer": {
    "payer_type": "org",
    "org_id": "org_buyer"
  },
  "payee": {
    "rid": "<org-id>/<function-slug>/<info.version>/<operationId>"
  },
  "max": 100000,
  "cur": "USD",
  "settlement": "standard"
}
```

- `exp` is 300 seconds after `iat`. `nbf` is 60 seconds before `iat`.
- `aud` is one string, the function's organization and slug.
- `payer` has `payer_type: "org"` with `org_id`, or `payer_type: "anonymous"` without `org_id`.
- `max` is the maximum authorized price in micros. `cur` is the currency, currently `USD`.
- `settlement` is `standard` for a normal paid call, `waived` when the caller's organization owns the function and nothing is charged, or `none` for an operation whose price is zero.
- A token may also carry `property`, the property the agent named.

### Verify a token locally

This is optional. Redemption is the check that counts, and a service that only reads the claims and redeems is correct. Verify locally to turn away bad tokens without a call to TollBit.

- TollBit's public keys (JWKS): `https://oauth.tollbit.com/.well-known/jwks.json`
- The expected `iss`: `https://gateway.tollbit.com/foundry`

1. Fetch the public keys and cache them. Fetch them again when a token names a `kid` you do not have. The keys URL cannot be worked out from `iss`.
2. Require `ES256` as the token header's `alg`. Never let the token choose the algorithm.
3. Pick the key whose `kid` matches the token header, and verify the signature.
4. Check that `exp` is in the future and `nbf` is in the past.
5. Check that `iss` is the expected value and that `tbt` is `tollbit-auth-token`. The key set also holds the keys of other TollBit tokens, so a good signature alone does not prove this is a TollBit auth token.
6. Check that `payee.rid` is this operation's RID.

Answer `401` when a check in steps 2 to 5 fails, and `403` for step 6. Then redeem as usual. Local checks cannot tell whether a token was already used or whether the payer has the balance. Only redemption can.
