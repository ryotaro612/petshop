# db

- The database is SQLite, not DuckDB, because golang-migrate has no DuckDB driver.
- Schema rules from *SQL Antipatterns* are in `migrations/CLAUDE.md`. For queries, which live in each feature's store (`project/store.go`): list columns instead of `SELECT *` (Implicit Columns), pass values only as parameters (SQL Injection), and use FTS5 rather than `LIKE '%…%'` to search long text such as prompts (Poor Man's Search Engine); a substring filter on short names may use `LIKE` with `%`, `_` and `\` escaped, since FTS5 cannot match inside Japanese words.
