export interface KV { name: string; value: string; disabled?: boolean }
export interface Env { name: string; vars: KV[] }
export interface Req {
  id: string; name: string; interfaceId?: string; operation?: string; kind: string; method: string; url: string
  soapVersion?: string; soapAction?: string; mediaType?: string; query?: KV[]; pathParams?: KV[]; headers?: KV[]
  auth: { type?: string; username?: string; password?: string }
  skipTls?: boolean; clientCert?: string; clientKey?: string; certPassword?: string; proxy?: string; timeoutMs?: number; bodyFile: string
}
export interface ReqData { request: Req; body: string }
export interface Result {
  method: string; url: string; sentHeaders: KV[]; sentBody: string; status: number; statusText: string; headers: KV[]
  body: string; binary: boolean; size: number; truncated: boolean; ms: number; error?: string
}
export interface History { id: number; time: string; result: Result }
export interface MockResp { id: string; name: string; status: number; mediaType?: string; encoding?: string; headers?: KV[]; delayMs?: number; entitize?: boolean; bodyFile: string }
export interface Rule { name: string; query: string; value: string; response: string; disabled?: boolean }
export interface MockOp {
  id: string; name: string; method?: string; path?: string; dispatch: string; xpath?: string; rules?: Rule[]
  defaultResponse?: string; responses: MockResp[]
}
export interface Mock { id: string; name: string; kind: string; port: number; path: string; localOnly?: boolean; requireSoapAction?: boolean; interfaceId?: string; operations: MockOp[]; running: boolean }
export interface Iface { id: string; name: string; kind: string; soapVersion?: string; endpoints: string[]; operations: { name: string; soapAction: string; method?: string; path?: string }[]; requests: { id: string; name: string; method: string; operation: string }[] }
export interface Project { id: string; name: string; dir: string; properties: KV[]; environments: Env[]; activeEnv: string; importNotes: string[] | null; interfaces: Iface[]; mocks: Mock[] }
export interface Entry {
  id: number; time: string; mockId: string; mock: string; opId: string; operation: string; response: string; method: string; url: string
  from: string; status: number; ms: number; error?: string; notes?: string[]; headers?: KV[]; body?: string; reply?: string
}

export interface Conn { id: string; name: string; host: string; port: number; sid?: string; service?: string; user: string; role?: string; color?: string; readOnly?: boolean; password?: string }
export interface Stmt { text: string; start: number; end: number; line: number; kind: string; verb: string; binds: string[]; error?: string; risk?: string; letters: string }
export interface Bind { name: string; type: string; value: string }
export interface Column { name: string; type: string; right?: boolean; fixed?: boolean; notNull?: boolean }
export interface Page { rows: (string | null)[][]; rowIds?: string[]; cut?: [number, number][]; more: boolean; open: boolean; error?: string }
export interface SqlResult extends Page { kind: string; verb: string; columns: Column[]; cursor: number; affected: number; ms: number; output: string[]; notes: string[]; owner?: string; table?: string; source?: [string, string]; errorAt: number; errorLine?: number; cancelled?: boolean; lost?: boolean }
export interface Change { action: string; rowId: string; values: Record<string, string | null>; old: Record<string, string | null> }
export interface DbObject { owner: string; kind: string; name: string; rows?: string; comment?: string; invalid?: boolean; parts?: boolean }
export interface FoundColumn { owner: string; table: string; kind: string; column: string; type: string; comment?: string }
export interface Section { columns: string[]; rows: string[][]; links?: (DbObject | null)[]; note?: string; text?: string }
export interface Past { time: string; conn: string; sql: string; ms: number; error?: string }

export interface Question { chat: string; conn: string; text: string; sql: string; error: string; tables: string[] }

export interface LogEvent {
  kind: string; line?: number; time?: number; thread?: string; request?: string; async?: string; code?: string
  caller?: string; service?: string; sender?: string; receiver?: string; status?: string; statusMessage?: string
  clientUrl?: string; traceId?: string; spanId?: string; parentSpanId?: string; inferred?: boolean; causes?: string[]
  site?: string; http?: string; exceptionId?: string; name?: string; value?: string; category?: string
  component?: string; description?: string; endpoint?: string; direction?: string
  payload?: { format: string; line: number; id: number; valueId: number; linked?: boolean }
  refs?: { source: string; line: number }[]
}
export interface LogCall {
  request?: string; messages: LogEvent[]; caller?: string; service?: string; receiver?: string
  clientUrl?: string; status?: string; statusMessage?: string; complete: boolean; duration?: number
}
export interface LogFlow {
  id: string; scope?: string; traceId?: string; spanIds?: string[]; entryCode?: string; threadOnly?: boolean
  hasAsync: boolean; thread?: string; threads?: string[]; start?: number; duration?: number; code: string
  status?: string; state: string; events: LogEvent[]; issues: LogEvent[]; integrations: LogCall[]
  logRanges?: { source: string; ranges: { line: number; last: number }[] }[]
}
export interface LogRecord { index: number; label: string; time?: number; duration: number; status?: string }
export interface LogRow {
  key: string; label: string; calls: number; samples: number; average?: number; median?: number; p95?: number
  slowest?: number; fastest?: number; known: number; errors: number; records?: LogRecord[]
}
export interface LogsView {
  files: string[]; flows: LogFlow[]; traces: LogFlow[]; spans: LogFlow[]
  stats: { unlinked?: number; unlinkedConfig?: number }
  metrics: { rows: LogRow[]; trend: { start: number; end: number; samples: number; average?: number; p95?: number; records?: LogRecord[] }[]; totals: Record<string, any> }
  notes: string[]
}
export interface RecentLog { id: string; openedAt: number; files: string[] }
export interface LogHistory { entries: RecentLog[]; restore: boolean }
export interface CompareRow { a?: any; b?: any; i: number; j: number; change: string }
export interface Comparison { calls: CompareRow[]; events: CompareRow[]; settings: CompareRow[]; issues: CompareRow[] }
export interface AlertThresholds { average: number; p95: number; slowest: number; newCodes: boolean }
export interface AlertBaseline { key: string; files: string[]; average: number; p95: number; slowest: number; flows: number; codes: string[]; updatedAt: number }
export interface LogAlert { kind: string; message: string; was: number; now: number; code?: string }
export interface AlertReport { key: string; files: string[]; baseline?: AlertBaseline; thresholds: AlertThresholds; alerts: LogAlert[]; first: boolean }
export interface BodyMatch { index: number; id: string; code: string; where: string; payload: number; label?: string; line: number; snippet: string; count: number }
export interface IssueHit { index: number; id: string; code: string; start?: number; line?: number }
export interface IssueGroup {
  key: string; kind: string; service?: string; code?: string; status?: string; message?: string
  site?: string; http?: string; count: number; flows: number; first?: number; last?: number; hits: IssueHit[]
}
export interface IssueReport { total: number; flows: number; scanned: number; groups: IssueGroup[] }
export interface TraceValue { line: number; label?: string; name?: string; raw: string; format?: string }
export interface SolveFile { path: string; size: number }
export interface SolveTree { dir: string; files: SolveFile[]; branch: string; repo: boolean; skipped: number; cut: boolean }
export interface PatchFile { oldPath: string; newPath: string; new?: boolean; deleted?: boolean; hunks: number; added: number; removed: number }
export interface Proposal { diff: string; files: PatchFile[] }
export interface TraceStep { name: string; activity?: string; thread?: string; spanId?: string; time?: number; line: number; methods?: string[]; records: number; input: TraceValue[]; output: TraceValue[]; config: TraceValue[]; issues: LogEvent[] }

interface Api {
  Shown(page: { asked: number; answered: number; files: number; runs: number }): Promise<void>
  SaveBytes(name: string, b64: string): Promise<string>
  SaveExportPDF(name: string, doc: string): Promise<string>
  OpenLogs(): Promise<LogsView | null>
  ReadLogs(files: string[]): Promise<LogsView>
  LogRaw(index: number, scope: string, source: string): Promise<string>
  LogPayload(id: number): Promise<string>
  LogCompare(first: number, second: number, scope: string, valuesOnly: boolean): Promise<Comparison>
  LogIssues(scope: string): Promise<IssueReport>
  LogSearchBodies(query: string, scope: string): Promise<BodyMatch[]>
  LogAlerts(): Promise<AlertReport>
  LogAcceptBaseline(): Promise<AlertReport>
  LogResetAlerts(): Promise<void>
  FormatLogXML(text: string): Promise<string>
  FormatXML(text: string): Promise<string>
  FormatJSON(text: string): Promise<string>
  LogSteps(index: number, scope: string, source: string): Promise<TraceStep[]>
  LogSummary(index: number, scope: string): Promise<string>
  SolveChoose(): Promise<SolveTree | null>
  SolveScan(dir: string): Promise<SolveTree>
  SolvePropose(folder: string, files: string[], evidence: string): Promise<Proposal>
  SolveApply(folder: string, diff: string, message: string, branch: string): Promise<string>
  AskLog(chat: string, text: string, summary: string): Promise<{ text: string; sent: string; firstMs: number; ms: number; stopped: boolean }>
  LogHistory(): Promise<LogHistory>
  RestoreOnStartup(on: boolean): Promise<LogHistory>
  RecentLogs(): Promise<RecentLog[]>
  OpenRecentLog(id: string): Promise<LogsView>
  RemoveRecentLog(id: string): Promise<void>
  ClearRecentLogs(): Promise<void>
  AISettings(): Promise<{ hasKey: boolean; model: string }>
  SaveAISettings(key: string, model: string): Promise<void>
  ForgetAIKey(): Promise<void>
  TestAIKey(key: string): Promise<{ name: string; models: { id: string; displayName: string }[] }>
  AIPreview(q: Question): Promise<{ text: string; hidden: number }>
  AskAI(q: Question): Promise<{ text: string; sent: string; firstMs: number; ms: number; stopped: boolean }>
  StopAI(chat: string): Promise<void>
  CloseAIChat(chat: string): Promise<void>
  SQLTables(sql: string): Promise<string[]>
  CheckNames(key: string, sql: string): Promise<string[]>
  Connections(): Promise<Conn[]>
  StatementStarts(text: string): Promise<number[]>
  DBSchemas(key: string): Promise<string[]>
  DBObjects(key: string, owner: string, text: string): Promise<{ schema: string; list: DbObject[]; cut: boolean }>
  DBFindColumns(key: string, owner: string, text: string): Promise<FoundColumn[]>
  DBDetail(key: string, owner: string, kind: string, name: string, section: string): Promise<Section>
  DBResolve(key: string, name: string): Promise<DbObject>
  SQLDeveloperConnections(): Promise<{ file: string; conns: Conn[]; notes: string[] }>
  ImportConnections(chosen: number[]): Promise<number>
  SaveConnection(c: Conn): Promise<string>
  DeleteConnection(id: string): Promise<void>
  TestConnection(c: Conn): Promise<void>
  OpenSheet(key: string, cid: string, password: string, remember: boolean): Promise<{ needPassword: boolean; message: string; schema: string }>
  CloseSheet(key: string): Promise<void>
  PrepareSQL(key: string, text: string): Promise<Stmt[]>
  RunSQL(key: string, st: Stmt, binds: Bind[]): Promise<SqlResult>
  FetchRows(key: string, cursor: number, n: number): Promise<Page>
  ReadText(key: string, owner: string, table: string, column: string, rowId: string): Promise<string>
  CloseResult(key: string, cursor: number): Promise<void>
  CancelSQL(key: string): Promise<void>
  EndTransaction(key: string, commit: boolean): Promise<boolean>
  ApplyEdits(key: string, owner: string, table: string, ch: Change[]): Promise<boolean>
  SQLNames(key: string): Promise<{ schema: string; tables: Record<string, string[]>; cut: boolean }>
  ExportSQL(key: string, st: Stmt, binds: Bind[], format: string, table: string): Promise<string>
  SQLHistory(text: string): Promise<Past[]>
  GetSheet(cid: string, n: number): Promise<string>
  SaveSheet(cid: string, n: number, text: string): Promise<void>
  State(): Promise<{ projects: Project[]; problems: string[] }>
  SetDirty(n: number): Promise<void>
  NewProject(name: string): Promise<string>
  OpenProject(): Promise<string>
  CloseProject(pid: string): Promise<void>
  ShowFolder(pid: string): Promise<void>
  SoapUIWorkspace(): Promise<{ file: string; exists: boolean }[]>
  ChooseSoapUI(): Promise<string[] | null>
  ImportSoapUI(file: string): Promise<string>
  SaveMeta(pid: string, m: { name: string; properties: KV[]; environments: Env[]; activeEnv: string }): Promise<void>
  DismissNotes(pid: string): Promise<void>
  ChooseFile(title: string, pattern: string): Promise<string>
  AddWSDL(pid: string, loc: string, skipTls: boolean): Promise<void>
  NewRequest(pid: string, iid: string, op: string, name: string): Promise<string>
  GetRequest(pid: string, id: string): Promise<ReqData>
  SaveRequest(pid: string, d: ReqData): Promise<ReqData>
  DuplicateRequest(pid: string, id: string): Promise<string>
  DeleteRequest(pid: string, id: string): Promise<void>
  Send(pid: string, token: string, d: ReqData): Promise<Result>
  CancelSend(token: string): Promise<void>
  History(id: string): Promise<History[]>
  Curl(pid: string, d: ReqData): Promise<string>
  StartMock(pid: string, mid: string): Promise<void>
  StopMock(mid: string): Promise<void>
  NewMock(pid: string, iid: string, name: string, port: number, path: string): Promise<string>
  SaveMock(pid: string, mid: string, s: { name: string; port: number; path: string; localOnly: boolean; requireSoapAction: boolean }): Promise<void>
  DeleteMock(pid: string, mid: string): Promise<void>
  AddMockOperation(pid: string, mid: string, method: string, path: string): Promise<string>
  GetScript(pid: string, mid: string, oid: string): Promise<string>
  SaveOperation(pid: string, mid: string, oid: string, s: { name: string; method: string; path: string; dispatch: string; xpath: string; rules: Rule[]; defaultResponse: string; script: string }): Promise<void>
  CheckScript(src: string): Promise<{ line: number; message: string }[]>
  GetResponse(pid: string, mid: string, oid: string, rid: string): Promise<{ response: MockResp; body: string }>
  SaveResponse(pid: string, mid: string, oid: string, d: { response: MockResp; body: string }): Promise<string>
  DeleteResponse(pid: string, mid: string, oid: string, rid: string): Promise<void>
  Traffic(): Promise<Entry[]>
  TrafficEntry(id: number): Promise<Entry>
  ClearTraffic(): Promise<void>
  Confirm(title: string, msg: string): Promise<boolean>
}
export const api: Api = (window as any).go.main.App
export const onTraffic = (f: (e: Entry) => void) => (window as any).runtime.EventsOn('traffic', f)
export const onAI = (f: (e: { chat: string; text: string; state: string }) => void) => (window as any).runtime.EventsOn('ai', f)
export const copyText = (s: string): Promise<boolean> => (window as any).runtime.ClipboardSetText(s)
