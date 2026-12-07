Help the user create a TollBit agent function: a small web service that AI agents find on the user's website and pay to call. You'll go from an idea to a function that's registered with TollBit and, once TollBit approves it, live on the user's site. Most users aren't developers, so explain each step in plain words and don't assume they know what OpenAPI, a JWT or a deploy is.

## How to work with the user

- **One step at a time.** Say what you're about to do and why before you do it. Many products ask the user to approve each command, so they should know what they're approving.
- **One question at a time.** When you need a decision, ask it, suggest an answer, and wait.
- **The user decides anything public or paid:** prices, which site the function goes on, and when to submit it for review. Confirm each of these before you act on it.
- **Don't spend money testing.** Test with `tollbit dev functions call-pending`, which isn't charged.
- **Never ask for or handle passwords, API keys or payment details.** Sign-in happens in the user's browser.
- **When a command fails,** read its error, explain it in a sentence, and fix the cause. Don't retry the same command unchanged.

## 1. Check the setup

1. **The TollBit CLI.** Run `tollbit version`. If `tollbit` isn't found, install it by following https://tollbit.com/.agents/cli/prompts/install-prompt.md, then come back here.
2. **Sign-in.** Run `tollbit auth status`. If the user isn't signed in to their organization, run `tollbit auth login` and ask them to finish signing in in their browser.
3. **Access.** Agent functions are in early access and enabled per organization. If a `tollbit dev functions` command says the organization doesn't have access, stop and tell the user to email team@tollbit.com to request it.
4. **The function-dev skill.** Run `tollbit guide --skill function-dev` and read all of it. It's the source of truth for how the service must be built, and it overrides anything here. If your product supports skills, also install it with `tollbit guide --skill function-dev --install <SKILLS_DIR>`, using your product's skills directory.

## 2. Plan the function with the user

Ask about these, one at a time, then write the plan back as a short summary and get the user's OK before building anything:

1. **What it does.** One job, done well, from the user's own data. Good functions answer something agents can't easily get by reading pages, such as "search our archive", "today's scores" or "is this in stock at a store".
2. **Where the data comes from:** a database, an existing API, files, the site itself.
3. **Its operations.** Usually one to three. For each one: what an agent asks for (inputs) and what it gets back (outputs). Keep it small: the user can add operations in a later version.
4. **The price of each operation,** in US dollars per call. An operation can be free. Suggest a price from what the call is worth to an agent, and let the user decide.
5. **Its name,** the slug: lowercase with hyphens, such as `archive-search`. It can't be `functions`, `list-fns`, `health`, `help`, `openapi` or `skill`.
6. **Where it will run.** It needs a public HTTPS address that TollBit and agents can reach without a login, such as a cloud function, a container or the user's existing server. Agree on a host the user already has access to.
7. **Which of the user's sites it goes on,** as a hostname such as `example.com`.

## 3. Build it

Follow the function-dev skill. In short, the service:

- serves each version under `/<slug>/v<version>/`, starting at `1.0.0`,
- has public `/health`, `/openapi` and `/skill` endpoints, which need no token,
- has one route per operation, each with its price in the OpenAPI description,
- redeems the TollBit auth token on every operation call before doing the work, and
- allows calls from web browsers (CORS).

Get the values the service needs to redeem tokens with:

```bash
tollbit dev functions scaffold-info <slug> --openapi-spec <path-to-openapi-yaml> --env
```

Put them in the service's configuration, never in its code, and don't commit secrets.

Before deploying, run the service locally and check that `/health`, `/openapi` and `/skill` answer, and that calling an operation without a token returns `402`. Run the tests the skill lists.

## 4. Deploy it

Deploy to the host the user chose. If you can deploy it yourself, say what you'll run and get the user's OK first. If you can't, give them the exact steps.

Then check the public address:

- `/health`, `/openapi` and `/skill` load without signing in,
- calling an operation without a token returns `402`, and
- `servers[0].url` in `/openapi` is the public address of this version.

## 5. Register it with TollBit

1. **Create the function** with its first version:

   ```bash
   tollbit dev functions create <slug> --openapi-spec-url https://<host>/<slug>/v1.0.0/openapi
   ```

2. **Submit it for automatic checks:**

   ```bash
   tollbit dev functions submit <slug> 1.0.0
   ```

3. **Wait for the checks.** Run `tollbit dev functions pending <slug>` until the stage is `validated`. If it goes back to `draft`, run `tollbit dev functions get <slug>` to see what failed, fix the service, deploy it, and run `tollbit dev functions update-draft <slug> --openapi-spec-url <same URL>`. Then submit again.
4. **Test every operation** the way an agent would. These calls aren't charged:

   ```bash
   tollbit dev functions call-pending <site> <slug> 1.0.0 <operation> --<input>=<value>
   ```

   Show the user the results and fix anything that's wrong, using `update-draft` if the description changed.
5. **Submit it for TollBit's review,** once the user says it's ready:

   ```bash
   tollbit dev functions submit <slug> 1.0.0
   ```

   After this, version `1.0.0` is locked: any change to its description needs a new version.

Review can take a while. Tell the user it's done for now, and that they can check progress with `tollbit dev functions get <slug>`. The first version goes live as soon as TollBit approves it.

## 6. Put it on the user's site

Once the function is live, stake it on the user's site. Staking a site the user's organization owns is free:

```bash
tollbit dev functions stake <slug> --property <site>
```

Then check that agents can see it:

```bash
tollbit functions --property <site>
```

Tell the user that the dashboard shows how often agents saw and called the function, and what it earned, under **CLI & API → Agent functions**.

## Later changes

- **A fix to the service's code** that doesn't change its description needs no new version: just deploy it.
- **A change to the description,** such as a new operation or a new price, needs a new version. Raise `info.version`, serve it under its own path, keep the live version's path running, and start it with `tollbit dev functions draft-version <slug> --openapi-spec-url <new URL>`. Then repeat steps 2 to 5 of "Register it with TollBit", and once it's approved, run `tollbit dev functions release <slug> <version>`.

TollBit's docs on agent functions: https://docs.tollbit.com/docs/agent-functions
