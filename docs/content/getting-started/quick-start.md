---
title: "Quick start"
description: "Fetch your first record with dexscreener."
weight: 30
---

Once `dexscreener` is on your `PATH`, fetch a page. The argument is the path
of the page on dexscreener.com (everything after the host), or a full URL:

```bash
dexscreener page <path>
```

By default you get an aligned table. Ask for JSON when you want to pipe it:

```bash
$ dexscreener page <path> -o json
[
  {
    "id": "<path>",
    "url": "https://dexscreener.com/<path>",
    "title": "<path>",
    "body": "..."
  }
]
```

## Shape the output

The same flags work on every command:

```bash
dexscreener page <path> --fields id,url        # keep only these columns
dexscreener page <path> --template '{{.Body}}' # just the body text
dexscreener page <path> -o jsonl | jq .url     # one object per line, into jq
```

`-o` takes `table`, `json`, `jsonl`, `csv`, `tsv`, `url`, or `raw`. Left to
`auto`, it prints a table to a terminal and JSONL into a pipe, so the same
command reads well by hand and parses cleanly downstream. See
[output formats](/reference/output/) for the full contract.

## Follow the links

`links` lists the pages a page links to, and each one is a path you can fetch in
turn:

```bash
dexscreener links <path> -n 10                 # the first ten links
dexscreener links <path> -o url                # just the URLs
dexscreener links <path> -o url | head -3 | xargs -n1 dexscreener page
```

## Serve it instead

The same operations are available over HTTP and to agents over MCP:

```bash
dexscreener serve --addr :7777 &
curl -s 'localhost:7777/v1/page/<path>'          # NDJSON, one record per line
dexscreener mcp                                # MCP over stdio: page, links
```

## What to build next

This scaffold ships one example type, `page`, wired end to end so the whole
chain works today. To make it really about dexscreener, model the records you
care about in `dexscreener/` and declare their operations in
`dexscreener/domain.go`. Each one you add shows up as a command here, a route
under `serve`, and a tool under `mcp`, with no extra wiring. The
[guides](/guides/) cover the common jobs.
