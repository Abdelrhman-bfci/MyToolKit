# What we did

State on 31 December 2026.

## Services (SoapUI)

- Import of SoapUI projects, with a report of anything not supported
- SOAP and REST requests: WSDL, headers, authentication, certificates, history, copy as cURL
- Several mocks at once, with sequence, random, query, XPath and script responses, delay and `?wsdl`
- Groovy mock scripts run without Java
- `mtk.exe` runs an import or a mock without the window

**Checked:** 3,872 calls gave the same answers as SoapUI. That comparison was not repeated after the last fixes. All 7 original files are unchanged.

## Databases (Oracle)

- Import of connections from SQL Developer, without passwords
- SQL sheets: run one statement or all, variables, stop, commit and roll back, history
- Edit rows in the result; export to Excel, CSV or INSERT
- Read-only connections

**Checked:** automatic tests on the local Oracle 11g and a full run through the window.

## Object browser

- List and search tables, views, sequences, indexes and code, in one schema or all
- Find a column in all tables
- Table details: columns, constraints, indexes, partitions, "Referenced by", triggers, grants, DDL
- One-click data, Write SELECT, F4 on a table name, pinned tables
- Choose which columns a result shows, and see one row from top to bottom

**Checked:** the database code passes its tests, and the app opens.
**Not checked:** the new screens. The window test was stopped before it reached them, and the last type check did not finish.

## Improved design

- Smaller lists, icons, favourites, and a colour and name for each environment
- Ctrl+K finds any table, connection, request, mock or command
- **Data** tab in a table: rows over the whole area, with a condition, sorting, editing and export
- Saved queries, find in rows, light or dark colours, status bar

**Checked:** type check, and the screens with invented data. **Not checked:** the new screens on a real database.

## AI assistant, first part

- Side panel with Ctrl+I: ask in Arabic or English, answers appear while they are written, Stop, follow-up questions
- **Explain with AI** under a failed statement, and **Ask AI** for selected SQL
- Fitting tables are suggested, and the tables and columns of the answer are checked in the database
- Values are hidden before sending, with **Preview**. Off for Production.

**Checked:** hiding of values, the conversation with a stand-in for Cursor, table descriptions and name checks on the local database, and the screens with invented data. Cursor's address answers from this PC.
**Not checked:** a real question with a real key.

## Small tools, first set

- One **Tools** tab, opened from Ctrl+K or the bottom bar, that works offline and keeps nothing on disk
- Format JSON and XML, List to IN, Date and time, Compare two texts, Base64 with files, JWT, URL
- Text selected in a sheet is taken along, and the result can replace it
- Pasted text that fits another tool gets a link to it

**Checked:** automatic tests of every tool, and the screens with invented data. **Not checked:** the save-file window of Base64, and dropping files.

## Tables with files and long texts

- The first rows came with the complete text of every long text column, so a documents table took minutes to open. Now only the first 1,000 characters of a long text are read, and only the size of a file. Opening the cell reads the rest.
- Local test with 60 files of 2 MB: 22 seconds before, 0.2 seconds now. The real documents table on the test database: 215 seconds before, 9.8 seconds now.

## Smart search

- **Data tab:** the search completes columns, operators and values while you type. Values come from the loaded rows.
- It also understands words, such as `status active created last 7 days`, `name contains mona`, `without email`, `newest first`. The condition is shown before it runs, and can be edited as SQL.
- **Ctrl+K, or "Write for me" in a sheet:** `count customers by status this month` puts the query in the sheet. It is not run.
- This works on this PC, without AI. When words are not understood, **Ask AI** can be chosen. It is off for Production.
- Checked: 44 sentences on the local Oracle. **Not checked:** the AI part with a real key.

## Known limits

- Words are understood in English only. A sentence about more than one table needs AI.

- An export, and a query with `FOR UPDATE`, still read complete files. **Find in rows** looks only at the loaded beginning of a long text.

- The window took 11 to 18 seconds to open in earlier measurements. The target was 2 seconds.
- Memory was about 225 MB with a database sheet open. The target was under 250 MB.
- Not tried yet: service-name and SYSDBA logins, a lost network connection, client certificates.

## Versions in `build\bin`

| File | Content |
|---|---|
| `MyToolKit-9.exe` | Newest: everything above, "Ask AI" is always the last line in both searches |
| `MyToolKit-8.exe` | The one before |
| `MyToolKit-7.exe` | Smart search with a long SQL text under the box |
| `MyToolKit-6.exe` | Without the smart search. The side panel is no longer cut off, and each start is timed step by step |
| `MyToolKit-5.exe` | The one before |
| `MyToolKit-4.exe` | Slow with tables that hold files |
| `MyToolKit-3.exe` | Without the small tools |
| `MyToolKit-2.exe` | Without the AI assistant |
| `MyToolKit-ui.exe` | The same without the log and the last cell-edit fix |
| `MyToolKit-db.exe` | Before the improved design |
| `MyToolKit-sql.exe` | Without the object browser |
| `MyToolKit-new.exe` | Services only |
| `MyToolKit.exe` | Oldest build |
