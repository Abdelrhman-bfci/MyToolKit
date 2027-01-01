# Ideas

## 1. AI assistant

**The idea:** ask anything inside the app, and let AI answer or do the work, using the Cursor account.

**Review:** good idea, most useful where the app already knows the context: the open sheet, the table's columns, the error on screen.

### How to connect to Cursor

| Way | Verdict |
|---|---|
| Take the login token that the Cursor editor stores and call Cursor's servers with it | No. Cursor staff say this is not allowed, even for personal use. |
| Run Cursor's own command-line tool with an API key made in the Cursor dashboard | Yes. Staff name this as a supported way. Usage counts on the Cursor account. |
| Use another provider's API key, or a model that runs inside the company | Good second option. The assistant should not depend on one provider. |

To check before building: the command-line tool on this PC, its speed, and whether the company's Cursor team allows it. Some users reported that it hangs, so every call needs a time limit and a Stop button.

### What it does

First version, answers only:

- Write SQL from a question, using the real table and column names
- Explain a query or an ORA- error, and suggest a fix
- Explain or write a Groovy mock script
- Make a mock response or test data from a WSDL or a table

Later, with actions: every action shows what it will do and waits for **Run**.

### Safety

- AI never runs INSERT, UPDATE, DELETE, DDL or COMMIT by itself.
- By default only the question, the SQL and the table structure are sent. **Row data, request bodies and passwords are not sent.** These systems hold customer identity and payment data.
- "What will be sent" can be seen before sending.
- AI can be turned off for each connection, and is off for production.

## 2. A more beautiful and easier design

**Review:** worth doing before more screens are added, because each new screen would need the change later. The present design is clear but plain.

| Today | Better |
|---|---|
| All connections look alike | Colour by environment: local, test, production. A clear production mark on the sheet too |
| Connection cards take a lot of space | One-line rows, with recent and favourite connections first |
| Many actions are text links | Icons with names, grouped by task |
| You must know where a function is | **Ctrl+K**: one box to find a table, request, mock, connection or command |
| An empty sheet shows nothing useful | Recent tables, queries and connections |
| Light or dark follows Windows | A choice in the app, with text size and compact or roomy lists |
| One fixed layout | Two sheets side by side, and a sidebar that can be hidden |

**Suggested way:** make two or three pictures of the main screen, choose one, then change the app. The speed must not suffer.

## 3. More ideas

| Idea | Why | Size |
|---|---|---|
| Ctrl+K search | Fastest way to reach anything | Small |
| Saved queries with names and variables | Same questions every day | Small |
| Format SQL, XML and JSON with one key | Daily use | Small |
| JSON, XML, Base64, JWT and date tools | No more pasting work data into websites | Small |
| Compare two texts, responses or rows | Find what changed | Medium |
| Compare a table between two databases | Test and production differences | Medium |
| Run one query on several connections | Same check on many environments | Medium |
| Find a request by its value in mock traffic | Faster investigation | Small |
| Make a mock from a real request and response | Ready in one click after a call | Exists for logged calls; make it easier to find |
| Log file viewer with search | Investigations next to the SQL | Medium |

**Recommended first:** Ctrl+K, saved queries, and the small text tools.

## Sources for the Cursor part

- [Cursor command line without a window](https://cursor.com/docs/cli/headless)
- [Cursor forum: using the token in other tools](https://forum.cursor.com/t/does-using-oh-my-pi-s-cursor-provider-or-an-openai-compatible-proxy-to-the-same-endpoints-violate-cursor-s-tos/167778)
- [Cursor forum: API and SDK terms](https://forum.cursor.com/t/api-sdk-terms-of-use-question/159741)
- [Cursor terms of service](https://cursor.com/terms-of-service)
- [Cursor forum: the command that hangs](https://forum.cursor.com/t/cursor-agent-p-print-headless-mode-hangs-indefinitely-and-never-returns/150246)
