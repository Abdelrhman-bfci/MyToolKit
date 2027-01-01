# Plan

**Goal:** one light Windows program for daily work, in place of SoapUI and SQL Developer, with room for more tools.

**Decisions**

- Desktop window: Go, Wails and Svelte. No Java and no Oracle client.
- The SoapUI part came first, then Oracle.
- SoapUI projects are imported into our own format. The original files are never changed.
- SQL covers four areas: data, objects, PL/SQL, and DBA tools.

| Step | Status |
|---|---|
| 1. Requests and mocks (SoapUI) | Done |
| 2. Oracle driver check | Done |
| 3. Connections and SQL sheets | Done |
| 4. Object browser | Built, waiting for the manual review |
| 5. Fixes from the review | Next |
| 6. New design | Built: the current design, improved. Waiting for the manual review |
| 7. Small tools | Next, see [5-ai-and-tools.md](5-ai-and-tools.md) |
| 8. AI assistant | Planned, see [5-ai-and-tools.md](5-ai-and-tools.md) |
| 9. PL/SQL editor, explain plan, SQL formatter | Postponed |
| 10. DBA tools | Planned |

**Rules**

- Nothing is committed to Oracle by itself. UPDATE and DELETE without WHERE ask first.
- Passwords are stored encrypted for the Windows user. They are never imported or written to project files.
- Tests write only to the table `MTK_TEST` in the local test schema, and drop it afterwards.

**Not included:** SoapUI test suites, load tests, other databases, step-by-step PL/SQL debugging.
