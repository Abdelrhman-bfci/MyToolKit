# MyToolKit

**Light, fast, intelligent, easy to use.**

A light Windows app for daily API and database work. **Services** replaces SoapUI for requests and mocks. **Databases** runs SQL on Oracle and shows its tables and other objects. The PL/SQL editor and DBA tools are not built yet.

Plan, progress and ideas are in [docs](docs/1-plan.md).

## Use it

Run `build\bin\MyToolKit-9.exe` and choose **Import from SoapUI**. Your SoapUI files are copied, never changed.

| Key | Action |
|---|---|
| Ctrl+Enter | Send the open request, or run the SQL statement at the cursor or the selection |
| F5 | Run the whole SQL sheet, up to the first error |
| F11, F12 | Commit, roll back |
| Ctrl+K | Find any table, connection, request, mock or command |
| F4 | Show the table or other object at the cursor |
| Ctrl+K, then a tool name | Small tools: format, list to IN, dates, compare, Base64, JWT, URL. Selected SQL text is taken along |
| Ctrl+I | Ask AI. It needs a Cursor key, see [docs/5-ai-and-tools.md](docs/5-ai-and-tools.md) |
| Ctrl+S | Save the open tab. A running mock uses the change at once |
| Ctrl+W | Close the tab |
| Ctrl+Tab | Next tab |
| Ctrl+F | Search in the editor |

## Where things are stored

- Projects: `%USERPROFILE%\MyToolKit\<project>`. Every body is a file of its own, so a project works well in Git.
- List of open projects and window data: `%APPDATA%\MyToolKit`
- Passwords are encrypted for your Windows account. Another person who opens the project must type them again. Passwords inside a request body are saved as they are.
- Earlier answers and mock calls are kept in memory only, until the app closes.

## Databases

- **Import SQL Developer** copies addresses and user names, not passwords.
- Every sheet has its own session. Nothing is committed by itself, and closing a sheet rolls back.
- Rows can be edited after `select * from one_table`, with or without `where` and `order by`. An edit is refused when somebody else changed the row meanwhile.
- The **Data** tab of a table shows its rows over the whole area, with a condition, sorting by a click on a column name, editing and export. It has a session of its own.
- The environment of a connection (local, test, production) is chosen under **Edit**. It only colours the connection; use **Read only** to prevent changes.
- The object list has a session of its own, so it does not wait for a running query. It never changes anything.
- PL/SQL blocks end with a line that holds only `/`, as in SQL*Plus.
- A connection marked read only runs queries only.
- Connections, sheets and the SQL history are in `%APPDATA%\MyToolKit`. The history keeps SQL text as it was typed, but leaves out statements that set a password.

## Mock scripts

Groovy scripts from SoapUI run without Java. The supported part covers `XmlHolder`, `GroovyUtils`, `mockRequest`, `requestContext`, `log`, `JsonSlurper`, text, lists, maps, dates, `Random` and `UUID`. Anything else gives an error with its line number, at import and in the script editor.

As in SoapUI, an XPath that finds nothing gives an empty array, so `holder["//X"]?.toString() ?: ""` gives `[]`, not an empty text.

## Without the window

    go build -o mtk.exe ./cmd/mtk
    mtk import "E:\mocks\x-soapui-project.xml" C:\projects\x
    mtk mock C:\projects\x "My MockService:9095"

## Build

Needs Go 1.25 or later, Node 22 and the Wails tool (`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.8`).

    wails build -skipbindings
    go test ./internal/...

The database tests run only with `MTK_ORA_TEST=user/password@host:port:sid`. They create a table `MTK_TEST` and drop it, and stop if it exists already.

`go run ./cmd/oracheck -user NAME` checks whether the driver works with a database. It changes nothing.

## Code

| Folder | Content |
|---|---|
| `app.go` | What the window can call |
| `frontend/src` | The window (Svelte) |
| `internal/project` | Project model and files |
| `internal/soapui` | SoapUI import |
| `internal/mock` | Mock servers |
| `internal/groovy` | Script interpreter. `testdata` holds answers recorded from SoapUI 5.10.1 |
| `internal/wsdl`, `internal/xmlx` | WSDL, sample messages, XPath |
| `internal/httpclient` | Sending requests |
| `db.go`, `internal/oracle` | Connections, sessions, SQL splitting, row editing, export |
