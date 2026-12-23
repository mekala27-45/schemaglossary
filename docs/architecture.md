# Architecture

## Shape

One direction of dependencies, standard library only:

- `internal/model`: shared types for tables, profiles, meanings,
  personal data flags, lineage hints, glossaries, and drift reports.
- `internal/ingest`: CSV, TSV, JSON row lists, and JSON schema
  descriptions. Refuses invalid input with every problem listed.
- `internal/profile`: per column measurement and value shape
  classification.
- `internal/infer`: role scoring from name tokens plus value
  evidence, descriptions, and personal data flags.
- `internal/lineage`: join hints from declared references, key
  naming, uniqueness, type fit, and value overlap.
- `internal/glossary`: assembly. Strips frequent values from flagged
  columns and stamps foreign key targets back onto entries.
- `internal/drift`: snapshot comparison with graded changes.
- `internal/export`: Markdown, escaped HTML, and JSON rendering.
- `internal/sample`: the synthetic shop dataset behind the demo.
- `internal/eval`: labeled gates with exact expected values.
- `cmd/schemaglossary`: demo, eval, profile, and drift commands.

## Decisions

Evidence over assertion. A role without its reasons is just a guess
with confidence paint on it. Every meaning lists the name and value
signals that scored it, and confidence caps below certainty unless a
schema declares the fact.

Name and value must agree for strong calls. `email` as a name scores
0.55 and email shaped values add 0.45. Either signal alone stays
visible but untrusted, which keeps a column named email holding
internal codes from reading as contact data, and catches personal
data hiding under a neutral name.

Flagged values never leave. Frequent values are useful for enums and
dangerous for personal data, so the glossary builder removes them
from flagged columns before any export runs. The export layer cannot
leak what it never receives.

Lineage needs a unique target. A join hint pointing at repeated
values multiplies rows, so hints require a primary key reading or
full uniqueness on the target, plus a name link. Value overlap then
raises or lowers confidence with measured evidence instead of hope.

Drift grades by reader impact. Removing a column breaks readers.
Adding one usually does not, unless it carries personal data. Type
widening such as integer to decimal reads as minor; other type moves
read as major. The verdict is the worst grade, so a pipeline can
block on breaking and warn on the rest.

Deterministic output. Column order follows the input, JSON row keys
scan in sorted order, ties break by name, and every rate rounds to
four places. The same files always produce byte identical glossaries,
which keeps drift reports honest.

## Tradeoffs

Rule based inference misses creative naming. The alternative, a model
call per column, costs money, leaks schema detail to a third party,
and cannot show its evidence. Rules with evidence win for a tool that
runs inside a data team boundary.

Whole file profiling keeps distinct counts and overlap exact. The
cost is memory on huge tables. Sampling is the roadmap answer, with
the honesty note that distinct counts become estimates there.
