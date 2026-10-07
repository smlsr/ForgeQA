# synthetic-data

Use this skill when a test needs rows that are realistic, repeatable and safe: a list that must paginate, an order with its customer, a table the code under test reads. The data comes from a schema and a seed. The same schema and seed give the same bytes on every run, so a failing test can be replayed exactly. No generator reads real data.

Do not use it to copy production rows, even masked ones.

## When to use it

- The acceptance criteria mention a dataset, a fixture, volume, pagination or sample data.
- A test needs foreign keys that must resolve.
- A skill such as `db-seed-and-query` needs a SQL seed, or a Playwright test needs a JSON fixture.

## How to use it

1. Write a schema in the project's `.forge/qa/datasets/<name>.json`. Start from `examples/orders-baseline.json`.
2. Name the dataset in the test plan (`TestPlan.data`). Stage S06 records the name; stage S09 records the version and fingerprint it used in `artifacts.json`.
3. Ask for the dataset through `ports.Datasets` (`Generate(schema, seed)` returns rows, `Load(id)` returns a stored one). For files, call `datasets.Engine.Generate(ctx, schema, seed, format)` and read `schema.sql` and `data.sql`, `<table>.csv` or `data.json` from the result.
4. Load SQL with the project's own loader (`psql -f schema.sql -f data.sql`) or use `data.json` as a fixture.
5. Assert on the data, not on the generator: row counts from the manifest, `JOIN` counts for relations, the fingerprint when a test must pin an exact dataset.

## Schema

```json
{
  "name": "orders-baseline",
  "locales": ["en_US"],
  "tables": [
    { "name": "customers", "rows": 50, "columns": [
      { "name": "id", "generator": "uuid", "unique": true },
      { "name": "email", "generator": "email", "unique": true },
      { "name": "payment_token", "generator": "template:'tok_{{uuid}}'" } ] },
    { "name": "orders", "rows": 200, "columns": [
      { "name": "id", "generator": "uuid", "unique": true },
      { "name": "customer_id", "generator": "ref:customers.id" },
      { "name": "status", "generator": "weighted:[[\"paid\",6],[\"refunded\",3],[\"disputed\",1]]" } ] }
  ]
}
```

Generators: `uuid`, `name`, `email`, `phone`, `address`, `date`, `datetime`, `int`, `float`, `bool`, `enum` (with `values`), `text`, `money`, `lorem`, `ref:<table.col>`, `template:'...'` (placeholders `{{uuid}}`, `{{row}}`, `{{digits:N}}`, `{{hex:N}}` and any argument-free generator) and `weighted:[[value, weight], ...]`.

Options: `unique`, `nullable` (about 10 percent NULL), `pattern` (a mask for `text`: `#` digit, `?` letter, `@` capital, `*` letter or digit, `%` digit 2-9), `min` and `max` for `int`, `float` and `money`, `from` and `to` for `date` and `datetime`, `relations: [{"from": "orders.customer_id", "to": "customers.id"}]` as an alternative to `ref:`.

A `ref:` target must be a `unique`, non-nullable column. Tables load parents first, whatever order the file lists them in.

## What the engine refuses

A column named like card, ssn or pan data (`card_number`, `ssn`, `pan_number`) fails with `pii_column_requires_masked_generator`. Mask it on purpose: `"generator": "template:'tok_{{uuid}}'"` or a `pattern` such as `4111-####-####-####`. Never put real numbers in a schema or a template.

## Versions

Each (schema, seed) pair is stored once as `datasets/{name}/v{N}/` with `manifest.json` (`name`, `version`, `schemaHash`, `seed`, `rowCounts`, `fingerprint`). Asking again returns the stored version. `Regenerate(name, newSeed)` stores the next version; older versions stay loadable, so a test pinned to v1 keeps passing.

## Anti-patterns

- Hard-coding generated values in an assertion. Assert on shape and counts, or pin the fingerprint.
- Editing generated files by hand. Change the schema or the seed instead.
- Relying on the order of columns that are not `unique`.
- Using `template:` or `pattern` to build something that looks like a live card or identity number.

## Example

`examples/orders-baseline.json`: customers, orders and refunds, 50 / 200 / 30 rows, with a masked `payment_token`, a weighted status and a money amount.
