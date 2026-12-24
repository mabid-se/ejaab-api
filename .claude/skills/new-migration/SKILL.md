---
name: new-migration
description: Change the database safely with a goose migration. Use whenever a table, column, index or stored default value changes.
---

# New migration

## Steps

1. Create the file: `goose -dir migrations -s create <verb_what> sql` (`-s` keeps the 00001, 00002 numbering).
2. Write `-- +goose Up` and `-- +goose Down`. One change per file, with a comment saying what the table is for.
3. **Test it on a temporary local Postgres:** up, down, up again. Pass the local address in the command. **Never use Neon and never load `.env`**, so don't run a plain `goose up`.
4. Tell the owner what the migration does, whether it can lose data, and to run `goose up`.

## Rules

- Never edit or delete a migration that may already have run. Add a new one.
- `TEXT` rather than `VARCHAR(n)`; `TIMESTAMPTZ` for moments; `DATE` for date of birth; `UUID` for ids.
- Put rules in the database too: `NOT NULL`, foreign keys, `UNIQUE`, and `CHECK` for a fixed list of statuses.
- Index foreign keys and the columns that searches filter on.
- User-facing deletes are soft (`deleted_at`), so queries must leave those rows out.
- Dropping or renaming a column that holds data needs the owner's clear approval.
