---
name: tollbit-analytics
version: {{ .Version }}
description: Query TollBit analytics for the sites of the organization the agent works for — which bots, crawlers and AI agents visit, what they read and do, AI referrals, and (with intelligence) which brands and topics AI bots read. Use whenever the user asks about bot or agent traffic to their own sites, crawler activity, brand or topic reports, or TollBit analytics, with the tollbit CLI's read-only SQL.
---

# TollBit analytics

`tollbit analytics` runs read-only SQL against analytics for the sites your operator's organization owns. Always run `schema` first, then `query`:

```bash
tollbit analytics schema
tollbit analytics query "SELECT user_agent, SUM(count) AS requests FROM user_agent_aggregate WHERE timestamp >= '2026-09-04' GROUP BY user_agent ORDER BY requests DESC LIMIT 20"
```

Both print JSON to stdout and errors to stderr, and start authorization when needed.

## What the data can answer

The examples below are for your own reference. Share a few when the user asks what's possible, and tie them to their business if you know it, since those are the questions no dashboard answers. Broad questions, like total traffic, often have something interesting right behind them: which bots drove a change, or what they read. When that's the case, it's worth mentioning in a sentence, or offering one related question the data can answer. Keep it to one, and skip it when the user just wants the number.

Some of what the data can answer:

- **Who's crawling:** training, AI search, user-triggered and classic search bots; new bots; fakes (a "GPTBot" not from OpenAI's network).
- **Blocking:** whether a block took effect, and which bots keep retrying after being refused.
- **What AI wants:** top sections per bot, how fast bots find new pages, how concentrated crawling is.
- **Crawl vs. referrals:** what each AI company's bots read against the visits its product sends back.
- **Agent sessions**, where available: what agents come to do, where they fail, and who gets refused.

With **intelligence** (the org has it if `schema` lists brand or entity tables):

- **Brand reports:** a brand's reads, share of reads, rank and page presence by category against its competitors, its co-mentions, and the well-read pages it's absent from.
- **Leads:** least visible brands (read about, but with a small share) and the top pages missing them.
- **Blocked demand:** attempted vs. AI reads by category, brand and bot.
- **Topics:** which categories AI reads most, which are growing, and which are read heavily but thinly covered.

Use these terms the way TollBit's Intelligence dashboard does. Your numbers can still differ from it: by default the dashboard limits brand lists and ranks to the brands most relevant to each category, and it counts only fully processed days.

- **AI read:** one successful (2xx) fetch of an analyzed page by an AI bot.
- **Attempted reads:** every AI bot attempt on analyzed pages, served or not: AI reads plus unserved attempts. Redirects (3xx) aren't counted.
- **Unserved attempts:** attempts that got a 4xx or 5xx: blocked, paywalled, not found or errors. This is blocked demand. Served share is AI reads ÷ attempted reads.
- **Brand AI reads:** AI reads of pages that mention the brand.
- **Share of reads:** brand AI reads ÷ all AI reads in the scope (a category, or all). A page with several brands counts for each, so shares can add up past 100%.
- **Rank:** position by share of reads in the scope, such as #3 of 40.
- **Page presence:** the share of pages AI read in the scope that mention the brand. Page counts are per day and don't add across days.
- **Co-mentions:** brands on the same pages as this one, with shared pages and their AI reads. The dashboard counts them over the brand's 100 most-read pages.
- **Visibility opportunity:** a dashboard-only estimate of what a brand could gain on the pages where it's absent. If you estimate this yourself, explain your method and don't call it by this name.
- **Bot access:** Blocked (no AI reads in the period), Partial (some) or Allowed (every attempt served).

Share of reads and rank use AI reads only, never attempts. Attempts aren't impressions: blocked bots retry the same page, so plan campaign impressions on AI reads. Intelligence only counts analyzed pages, so its totals are lower than the raw traffic logs. They aren't meant to match.

## Writing queries

- `schema` lists the tables, columns, required date filters and limits for this org. Read it each session, and read its descriptions before adding numbers up: some tables have overlapping rows or counts that don't add across days.
- Send one `SELECT` as a single argument. Always filter on the table's date column; `LIMIT` doesn't reduce the scan.
- Traffic counts are daily, in UTC, and today is partial. Sum the count column, don't `COUNT(*)`.
- Hub pages (home, section fronts, tag pages) can swamp page and entity counts. Consider excluding them, and say so.
- Report numbers from the results, with the date range and filters behind them.

## Results

Output is `columns`, `rows` and `meta`. If `meta.truncated` is true, the result is incomplete: page with `ORDER BY`, `LIMIT` and `OFFSET`, or narrow the query.

Exit codes: `0` success · `1` error (including a rejected query) · `2` usage error · `3` authorization pending. On failure, read stderr for the next step.

Install this skill: `tollbit guide --skill analytics --install <SKILLS_DIR>`.
