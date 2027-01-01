# AI assistant and small tools

**Light, fast, intelligent, easy to use.** Every feature has to pass these four:

| Word | Rule |
|---|---|
| Light | No AI model inside the app and no big library. Nothing loads before its first use. |
| Fast | The answer appears word by word, and Stop always works. The small tools work offline. |
| Intelligent | Answers use the real tables, columns and errors on the screen. SQL is checked before it is shown. |
| Easy | One place to ask, and a button where the problem is. No settings needed for daily use. |

## Small tools

They work on this PC. Nothing is sent anywhere.

| Tool | What it does | First set |
|---|---|---|
| Format | Tidy or shrink JSON and XML | Yes |
| Base64 | Encode and decode text and files | Yes |
| JWT | Show the content and expiry of a token | Yes |
| Date and time | Unix time to date and back, in Cairo time and UTC | Yes |
| List to IN | Turn pasted lines into `'a', 'b', 'c'` for SQL | Yes |
| Compare | Show the differences between two texts | Yes |
| URL | Encode and decode | Yes |
| Hash | MD5, SHA-256, HMAC | Later |
| UUID and test data | IDs, names, phone numbers | Later |
| XPath and JSONPath | Try an expression on a message | Later |
| Regular expression | Try it on a text | Later |
| JSON and XML | Convert one to the other | Later |

The first set is built. The tools open from Ctrl+K or **Tools** in the bottom bar, and take the selected text of a sheet along.

## AI assistant

### What it can do

| Where | Action | Step |
|---|---|---|
| Error in a sheet | **Explain** the ORA- error and suggest a fix | 1 |
| SQL sheet | Write SQL from a question in Arabic or English | 1 |
| SQL sheet | Explain the selected SQL | 1 |
| Anywhere | Ask a question in a side panel | 1 |
| Mock script | Write or explain a Groovy script | 2 |
| Mock | Make a response from a WSDL or an example | 2 |
| Failed request or mock call | Explain the likely reason | 2 |
| Table | Describe a table and suggest useful queries | 2 |
| App | Do a task in steps, each one confirmed with **Run** | 3 |

### How it gets intelligent answers

1. The app suggests tables whose names fit the question or the SQL. They are shown under the question and can be taken off, and others can be added.
2. It sends only their names, columns, types, keys and comments, not the whole schema.
3. It looks in the database whether the tables and columns of the answer exist. If not, it says so and offers **Ask for a correction**.
4. **Put in sheet** adds the SQL to the sheet. The user reads it and runs it.

### Which AI

The company's Cursor key, through Cursor's public service at `api.cursor.com`. Nothing has to be installed. A conversation is a Cursor "cloud agent" without a repository.

| Checked on 31 December 2026, from this PC | Result |
|---|---|
| `api.cursor.com` | Can be reached |
| `api.x.ai`, `docs.x.ai` and `docs.grok.com` (Cursor's new owner and name) | Blocked by Kaspersky |

Still unknown until the first real question: whether the company plan allows this kind of key, how long the first word takes, and what a question costs.

The login token stored by the Cursor editor is not used: see [4-ideas.md](4-ideas.md).

### Safety

- Off until a key is entered. Off for connections marked as Production, also inside the program and not only on the screen.
- Rows, request bodies, passwords and connection addresses are never added by the app.
- Values in single quotes, e-mail addresses and numbers of 6 digits or more are replaced by `HIDDEN_1` and so on, and put back in the answer on this PC. **Preview** shows the exact text before it is sent.
- Names of people in a normal sentence are not recognised.
- The key is stored encrypted for the Windows user.
- AI never runs anything by itself.
- A conversation is deleted at Cursor with **New question**, or when the program closes. If that fails, it is tried again later.

### Steps

0. **Trial:** connect, ask one question, measure the time to the first word. *Built. Waits for the key.*
1. **Ask and explain:** side panel, explain error, explain SQL, write SQL. *Built. Not tried with the real service yet.*
2. **Services:** scripts, mock responses, failed calls, table description.
3. **Actions:** tasks in steps, each one confirmed.

### Needed before the first real question

- [ ] Permission from the company to send SQL and table structure to Cursor
- [ ] A Cursor key, entered in the program under **Ask AI**, **Settings**
- [ ] The important connections marked as Production under **Edit**
