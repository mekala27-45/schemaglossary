# schemaglossary

Data dictionary builder in Go. It profiles table files, infers what
each column means with the evidence behind the call, flags personal
data, finds likely joins between tables, exports the glossary, and
compares two snapshots so schema drift gets graded before it breaks
readers.

Live demo: https://mekala27-45.github.io/schemaglossary/

## Why

Most warehouses have tables nobody documented. A new analyst opens
`orders` and guesses: is `total_amount` before or after discount, is
`customer_id` safe to join on, does anything here hold personal data,
and did last week schema edit break the dashboard. schemaglossary
answers from the data itself. Every meaning carries evidence and a
confidence score, so a reviewer can trust the strong calls and check
the weak ones instead of re-deriving everything by hand.

## Quick start

```sh
go run ./cmd/schemaglossary demo
go run ./cmd/schemaglossary eval
go run ./cmd/schemaglossary profile examples/customers.csv examples/orders.csv
go run ./cmd/schemaglossary profile --format md examples/customers.csv examples/orders.csv
go run ./cmd/schemaglossary profile --out reports examples/customers.csv examples/orders.csv
go run ./cmd/schemaglossary profile examples/schema.json
go run ./cmd/schemaglossary drift --before examples/orders.csv --after orders=examples/orders.csv
```

Exit codes: 0 success, 1 eval gate failure or breaking drift,
2 refused input. A file may be given as `name=path` to set the table
name; otherwise the file name becomes the table name.

## Inputs

- CSV and TSV files with a header row. Empty cells are nulls.
- JSON row lists: `[{"id": 1, "name": "Maya"}]`, or a named form
  `{"table": "people", "rows": [...]}`. Sparse keys become nulls.
- JSON schema descriptions with declared types, primary keys,
  references, and comments:

```json
{"tables": [{"name": "books", "columns": [
  {"name": "book_id", "type": "bigint", "primary_key": true},
  {"name": "author_id", "type": "bigint", "references": "authors.author_id"},
  {"name": "price", "type": "numeric"}
]}]}
```

Invalid input is refused with every problem listed at once: duplicate
or empty column names, ragged rows, duplicate table names, unknown
schema fields, empty files, and JSON objects with neither a tables
key nor a rows key.

## What it measures

- Column profile: inferred type (integer, decimal, boolean, date,
  datetime, email, uuid, url, ip address, phone, enum, text), null
  rate, distinct count, unique rate, length range, numeric range and
  mean, frequent values for low cardinality columns, value patterns.
- Meaning inference: name tokens plus value evidence score candidate
  roles such as primary key, foreign key, money amount, status,
  created at, email address, and free text. The winning role ships
  with a plain language description, a confidence score, and the
  evidence list behind it. A schema comment wins over the inferred
  description.
- Personal data flags: contact, direct identifier, demographic,
  location, financial, government id, and credential categories with
  severity, basis, and handling guidance. Value shapes flag columns
  whose names hide the content, including dashed nine digit numbers
  and card numbers that pass the checksum. Frequent values are
  stripped from flagged columns, so raw personal values never reach
  an export.
- Lineage hints: declared references first, then key naming such as
  `orders.customer_id` pointing at `customers`, target uniqueness,
  type fit, and measured value overlap. Each hint carries cardinality,
  confidence, and evidence. Two table keys sharing a name do not
  count as a join.
- Drift comparison: added and removed tables and columns, type moves
  with widening treated as minor, role moves, key and reference
  changes, null rate and cardinality shifts, and new personal data
  categories. Changes grade as breaking, major, or minor, and the
  verdict is the worst grade present.

## Exports

Markdown for review, escaped HTML with no scripts for sharing, and
JSON for pipelines. `--out dir` writes all three at once.

## Evaluation

`go run ./cmd/schemaglossary eval` runs labeled gates over the built
in shop dataset: 17 column roles exact, personal data flags exact
with clean columns unflagged, flagged values withheld from exports,
both lineage hints exact at full value overlap, planted drift changes
exact with a breaking verdict, identical snapshots stable, hidden
sensitive shapes flagged under innocent names, declared schema
lineage, and six invalid inputs refused.

## Architecture

Standard library only. Ingest, profile, infer, lineage, glossary,
drift, export, sample, and eval are separate packages with one
direction of dependencies. See docs/architecture.md for the design
decisions and tradeoffs.

## Limits

- Meaning inference is rule based. A column named `value_3` with
  decimal values stays a low confidence attribute, on purpose.
- Profiling reads whole files into memory. Very large tables should
  be sampled before profiling; rates and overlap still read correctly
  on a fair sample, distinct counts become estimates.
- Value overlap uses exact text equality, so keys stored as `001`
  in one table and `1` in another will not match.
- Personal data detection covers common shapes and names. It is a
  review aid, not a compliance verdict.

## Roadmap

- Sampled profiling mode for large files with distinct count sketches.
- Rename detection in drift through type and value similarity.
- Glossary merge that keeps human edits across rebuilds.
- dbt and warehouse catalog export formats.
