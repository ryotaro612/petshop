# db

- The database is SQLite, not DuckDB, because golang-migrate has no DuckDB driver.
- Schema rules from *SQL Antipatterns* are in `migrations/CLAUDE.md`. For queries, which live in the Go handlers: list columns instead of `SELECT *` (Implicit Columns), pass values only as parameters (SQL Injection), and use FTS5 rather than `LIKE '%…%'` for text search (Poor Man's Search Engine).
