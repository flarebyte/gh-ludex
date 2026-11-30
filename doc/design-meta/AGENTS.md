# Finding specifications

The source is in `examples/`. The generated report in `doc/design/` provides the full design for review. Run the following from the repository root to find and retrieve relevant concepts.

```sh
rg -n '^tokens(\.[^,]+)?,' doc/design-meta/examples/concepts.csv
rg -l -F 'tokens.attribution' doc/design-meta/examples -g '*.csv'
rg -n '(^|,)"?tokens\.attribution"?(,|$)' doc/design-meta/examples -g '*.csv'
```

Inspect the matching files' headers and related examples in `app.cue`. Text matches identify candidate records. Use a CSV parser for exact column checks. The `status` column in `spec.csv` distinguishes agreed behavior, proposals, observations and reviewed dependencies. Open questions live in `open-questions.csv`.

Keep concept IDs canonical and CSV records on one physical line. Update the source and regenerate the report.

```sh
flyb validate --config doc/design-meta
flyb generate markdown --config doc/design-meta
```
