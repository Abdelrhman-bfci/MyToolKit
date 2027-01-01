export namespace ai {
	
	export class Model {
	    id: string;
	    displayName: string;
	
	    static createFrom(source: any = {}) {
	        return new Model(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.displayName = source["displayName"];
	    }
	}

}

export namespace httpclient {
	
	export class Result {
	    method: string;
	    url: string;
	    sentHeaders: project.KV[];
	    sentBody: string;
	    status: number;
	    statusText: string;
	    headers: project.KV[];
	    body: string;
	    binary: boolean;
	    size: number;
	    truncated: boolean;
	    ms: number;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.method = source["method"];
	        this.url = source["url"];
	        this.sentHeaders = this.convertValues(source["sentHeaders"], project.KV);
	        this.sentBody = source["sentBody"];
	        this.status = source["status"];
	        this.statusText = source["statusText"];
	        this.headers = this.convertValues(source["headers"], project.KV);
	        this.body = source["body"];
	        this.binary = source["binary"];
	        this.size = source["size"];
	        this.truncated = source["truncated"];
	        this.ms = source["ms"];
	        this.error = source["error"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace main {
	
	export class AIKey {
	    name: string;
	    models: ai.Model[];
	
	    static createFrom(source: any = {}) {
	        return new AIKey(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.models = this.convertValues(source["models"], ai.Model);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class AISettings {
	    hasKey: boolean;
	    model: string;
	
	    static createFrom(source: any = {}) {
	        return new AISettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hasKey = source["hasKey"];
	        this.model = source["model"];
	    }
	}
	export class Answer {
	    text: string;
	    sent: string;
	    firstMs: number;
	    ms: number;
	    stopped: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Answer(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.sent = source["sent"];
	        this.firstMs = source["firstMs"];
	        this.ms = source["ms"];
	        this.stopped = source["stopped"];
	    }
	}
	export class FoundConns {
	    file: string;
	    conns: oracle.Conn[];
	    notes: string[];
	
	    static createFrom(source: any = {}) {
	        return new FoundConns(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.file = source["file"];
	        this.conns = this.convertValues(source["conns"], oracle.Conn);
	        this.notes = source["notes"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class HistoryItem {
	    id: number;
	    // Go type: time
	    time: any;
	    requestId: string;
	    name: string;
	    result?: httpclient.Result;
	
	    static createFrom(source: any = {}) {
	        return new HistoryItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.time = this.convertValues(source["time"], null);
	        this.requestId = source["requestId"];
	        this.name = source["name"];
	        this.result = this.convertValues(source["result"], httpclient.Result);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Meta {
	    name: string;
	    properties: project.KV[];
	    environments: project.Environment[];
	    activeEnv: string;
	
	    static createFrom(source: any = {}) {
	        return new Meta(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.properties = this.convertValues(source["properties"], project.KV);
	        this.environments = this.convertValues(source["environments"], project.Environment);
	        this.activeEnv = source["activeEnv"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class MockSettings {
	    name: string;
	    port: number;
	    path: string;
	    localOnly: boolean;
	    requireSoapAction: boolean;
	
	    static createFrom(source: any = {}) {
	        return new MockSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.port = source["port"];
	        this.path = source["path"];
	        this.localOnly = source["localOnly"];
	        this.requireSoapAction = source["requireSoapAction"];
	    }
	}
	export class OpSettings {
	    name: string;
	    method: string;
	    path: string;
	    dispatch: string;
	    xpath: string;
	    rules: project.Rule[];
	    defaultResponse: string;
	    script: string;
	
	    static createFrom(source: any = {}) {
	        return new OpSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.method = source["method"];
	        this.path = source["path"];
	        this.dispatch = source["dispatch"];
	        this.xpath = source["xpath"];
	        this.rules = this.convertValues(source["rules"], project.Rule);
	        this.defaultResponse = source["defaultResponse"];
	        this.script = source["script"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Opened {
	    needPassword: boolean;
	    message: string;
	    schema: string;
	
	    static createFrom(source: any = {}) {
	        return new Opened(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.needPassword = source["needPassword"];
	        this.message = source["message"];
	        this.schema = source["schema"];
	    }
	}
	export class PageTimes {
	    asked: number;
	    answered: number;
	    files: number;
	    runs: number;
	
	    static createFrom(source: any = {}) {
	        return new PageTimes(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.asked = source["asked"];
	        this.answered = source["answered"];
	        this.files = source["files"];
	        this.runs = source["runs"];
	    }
	}
	export class Prepared {
	    text: string;
	    start: number;
	    end: number;
	    line: number;
	    kind: string;
	    verb: string;
	    binds: string[];
	    error?: string;
	    risk?: string;
	    letters: string;
	
	    static createFrom(source: any = {}) {
	        return new Prepared(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.start = source["start"];
	        this.end = source["end"];
	        this.line = source["line"];
	        this.kind = source["kind"];
	        this.verb = source["verb"];
	        this.binds = source["binds"];
	        this.error = source["error"];
	        this.risk = source["risk"];
	        this.letters = source["letters"];
	    }
	}
	export class Preview {
	    text: string;
	    hidden: number;
	
	    static createFrom(source: any = {}) {
	        return new Preview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.hidden = source["hidden"];
	    }
	}
	export class Question {
	    chat: string;
	    conn: string;
	    text: string;
	    sql: string;
	    error: string;
	    tables: string[];
	
	    static createFrom(source: any = {}) {
	        return new Question(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.chat = source["chat"];
	        this.conn = source["conn"];
	        this.text = source["text"];
	        this.sql = source["sql"];
	        this.error = source["error"];
	        this.tables = source["tables"];
	    }
	}
	export class RequestData {
	    request: project.Request;
	    body: string;
	
	    static createFrom(source: any = {}) {
	        return new RequestData(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.request = this.convertValues(source["request"], project.Request);
	        this.body = source["body"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ResponseData {
	    response: project.MockResponse;
	    body: string;
	
	    static createFrom(source: any = {}) {
	        return new ResponseData(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.response = this.convertValues(source["response"], project.MockResponse);
	        this.body = source["body"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ScriptProblem {
	    line: number;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new ScriptProblem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.line = source["line"];
	        this.message = source["message"];
	    }
	}
	export class WorkspaceItem {
	    file: string;
	    exists: boolean;
	
	    static createFrom(source: any = {}) {
	        return new WorkspaceItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.file = source["file"];
	        this.exists = source["exists"];
	    }
	}

}

export namespace mock {
	
	export class Entry {
	    id: number;
	    // Go type: time
	    time: any;
	    mockId: string;
	    mock: string;
	    opId: string;
	    operation: string;
	    response: string;
	    method: string;
	    url: string;
	    from: string;
	    status: number;
	    ms: number;
	    error?: string;
	    notes?: string[];
	    headers?: project.KV[];
	    body?: string;
	    reply?: string;
	
	    static createFrom(source: any = {}) {
	        return new Entry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.time = this.convertValues(source["time"], null);
	        this.mockId = source["mockId"];
	        this.mock = source["mock"];
	        this.opId = source["opId"];
	        this.operation = source["operation"];
	        this.response = source["response"];
	        this.method = source["method"];
	        this.url = source["url"];
	        this.from = source["from"];
	        this.status = source["status"];
	        this.ms = source["ms"];
	        this.error = source["error"];
	        this.notes = source["notes"];
	        this.headers = this.convertValues(source["headers"], project.KV);
	        this.body = source["body"];
	        this.reply = source["reply"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace oracle {
	
	export class Bind {
	    name: string;
	    type: string;
	    value: string;
	
	    static createFrom(source: any = {}) {
	        return new Bind(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.type = source["type"];
	        this.value = source["value"];
	    }
	}
	export class string {
	
	
	    static createFrom(source: any = {}) {
	        return new string(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	
	    }
	}
	export class Change {
	    action: string;
	    rowId: string;
	    values: Record<string, string>;
	    old: Record<string, string>;
	
	    static createFrom(source: any = {}) {
	        return new Change(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.action = source["action"];
	        this.rowId = source["rowId"];
	        this.values = source["values"];
	        this.old = source["old"];
	    }
	}
	export class Column {
	    name: string;
	    type: string;
	    right?: boolean;
	    fixed?: boolean;
	    notNull?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Column(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.type = source["type"];
	        this.right = source["right"];
	        this.fixed = source["fixed"];
	        this.notNull = source["notNull"];
	    }
	}
	export class Conn {
	    id: string;
	    name: string;
	    host: string;
	    port: number;
	    sid?: string;
	    service?: string;
	    user: string;
	    role?: string;
	    color?: string;
	    readOnly?: boolean;
	    password?: string;
	
	    static createFrom(source: any = {}) {
	        return new Conn(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.sid = source["sid"];
	        this.service = source["service"];
	        this.user = source["user"];
	        this.role = source["role"];
	        this.color = source["color"];
	        this.readOnly = source["readOnly"];
	        this.password = source["password"];
	    }
	}
	export class FoundColumn {
	    owner: string;
	    table: string;
	    kind: string;
	    column: string;
	    type: string;
	    comment?: string;
	
	    static createFrom(source: any = {}) {
	        return new FoundColumn(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.owner = source["owner"];
	        this.table = source["table"];
	        this.kind = source["kind"];
	        this.column = source["column"];
	        this.type = source["type"];
	        this.comment = source["comment"];
	    }
	}
	export class Names {
	    schema: string;
	    tables: Record<string, Array<string>>;
	    cut: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Names(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.schema = source["schema"];
	        this.tables = source["tables"];
	        this.cut = source["cut"];
	    }
	}
	export class Object {
	    owner: string;
	    kind: string;
	    name: string;
	    rows?: string;
	    comment?: string;
	    invalid?: boolean;
	    parts?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Object(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.owner = source["owner"];
	        this.kind = source["kind"];
	        this.name = source["name"];
	        this.rows = source["rows"];
	        this.comment = source["comment"];
	        this.invalid = source["invalid"];
	        this.parts = source["parts"];
	    }
	}
	export class Objects {
	    schema: string;
	    list: Object[];
	    cut: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Objects(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.schema = source["schema"];
	        this.list = this.convertValues(source["list"], Object);
	        this.cut = source["cut"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Page {
	    rows: string[][];
	    rowIds?: string[];
	    cut?: number[][];
	    more: boolean;
	    open: boolean;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new Page(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rows = source["rows"];
	        this.rowIds = source["rowIds"];
	        this.cut = source["cut"];
	        this.more = source["more"];
	        this.open = source["open"];
	        this.error = source["error"];
	    }
	}
	export class Past {
	    // Go type: time
	    time: any;
	    conn: string;
	    sql: string;
	    ms: number;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new Past(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.time = this.convertValues(source["time"], null);
	        this.conn = source["conn"];
	        this.sql = source["sql"];
	        this.ms = source["ms"];
	        this.error = source["error"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Result {
	    rows: string[][];
	    rowIds?: string[];
	    cut?: number[][];
	    more: boolean;
	    open: boolean;
	    error?: string;
	    kind: string;
	    verb: string;
	    columns: Column[];
	    cursor: number;
	    affected: number;
	    ms: number;
	    output: string[];
	    notes: string[];
	    owner?: string;
	    table?: string;
	    source?: string[];
	    errorAt: number;
	    errorLine?: number;
	    cancelled?: boolean;
	    lost?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Result(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rows = source["rows"];
	        this.rowIds = source["rowIds"];
	        this.cut = source["cut"];
	        this.more = source["more"];
	        this.open = source["open"];
	        this.error = source["error"];
	        this.kind = source["kind"];
	        this.verb = source["verb"];
	        this.columns = this.convertValues(source["columns"], Column);
	        this.cursor = source["cursor"];
	        this.affected = source["affected"];
	        this.ms = source["ms"];
	        this.output = source["output"];
	        this.notes = source["notes"];
	        this.owner = source["owner"];
	        this.table = source["table"];
	        this.source = source["source"];
	        this.errorAt = source["errorAt"];
	        this.errorLine = source["errorLine"];
	        this.cancelled = source["cancelled"];
	        this.lost = source["lost"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Section {
	    columns: string[];
	    rows: string[][];
	    links?: Object[];
	    note?: string;
	    text?: string;
	
	    static createFrom(source: any = {}) {
	        return new Section(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.columns = source["columns"];
	        this.rows = source["rows"];
	        this.links = this.convertValues(source["links"], Object);
	        this.note = source["note"];
	        this.text = source["text"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Statement {
	    text: string;
	    start: number;
	    end: number;
	    line: number;
	    kind: string;
	    verb: string;
	    binds: string[];
	    error?: string;
	    risk?: string;
	
	    static createFrom(source: any = {}) {
	        return new Statement(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.text = source["text"];
	        this.start = source["start"];
	        this.end = source["end"];
	        this.line = source["line"];
	        this.kind = source["kind"];
	        this.verb = source["verb"];
	        this.binds = source["binds"];
	        this.error = source["error"];
	        this.risk = source["risk"];
	    }
	}

}

export namespace project {
	
	export class Auth {
	    type?: string;
	    username?: string;
	    password?: string;
	
	    static createFrom(source: any = {}) {
	        return new Auth(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.username = source["username"];
	        this.password = source["password"];
	    }
	}
	export class KV {
	    name: string;
	    value: string;
	    disabled?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new KV(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.value = source["value"];
	        this.disabled = source["disabled"];
	    }
	}
	export class Environment {
	    name: string;
	    vars: KV[];
	
	    static createFrom(source: any = {}) {
	        return new Environment(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.vars = this.convertValues(source["vars"], KV);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	
	export class MockResponse {
	    id: string;
	    name: string;
	    status: number;
	    mediaType?: string;
	    encoding?: string;
	    headers?: KV[];
	    delayMs?: number;
	    entitize?: boolean;
	    bodyFile: string;
	
	    static createFrom(source: any = {}) {
	        return new MockResponse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.status = source["status"];
	        this.mediaType = source["mediaType"];
	        this.encoding = source["encoding"];
	        this.headers = this.convertValues(source["headers"], KV);
	        this.delayMs = source["delayMs"];
	        this.entitize = source["entitize"];
	        this.bodyFile = source["bodyFile"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Request {
	    id: string;
	    name: string;
	    interfaceId?: string;
	    operation?: string;
	    kind: string;
	    method: string;
	    url: string;
	    soapVersion?: string;
	    soapAction?: string;
	    mediaType?: string;
	    query?: KV[];
	    pathParams?: KV[];
	    headers?: KV[];
	    auth: Auth;
	    skipTls?: boolean;
	    clientCert?: string;
	    clientKey?: string;
	    certPassword?: string;
	    proxy?: string;
	    timeoutMs?: number;
	    bodyFile: string;
	
	    static createFrom(source: any = {}) {
	        return new Request(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.interfaceId = source["interfaceId"];
	        this.operation = source["operation"];
	        this.kind = source["kind"];
	        this.method = source["method"];
	        this.url = source["url"];
	        this.soapVersion = source["soapVersion"];
	        this.soapAction = source["soapAction"];
	        this.mediaType = source["mediaType"];
	        this.query = this.convertValues(source["query"], KV);
	        this.pathParams = this.convertValues(source["pathParams"], KV);
	        this.headers = this.convertValues(source["headers"], KV);
	        this.auth = this.convertValues(source["auth"], Auth);
	        this.skipTls = source["skipTls"];
	        this.clientCert = source["clientCert"];
	        this.clientKey = source["clientKey"];
	        this.certPassword = source["certPassword"];
	        this.proxy = source["proxy"];
	        this.timeoutMs = source["timeoutMs"];
	        this.bodyFile = source["bodyFile"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class Rule {
	    name: string;
	    query: string;
	    value: string;
	    response: string;
	    disabled?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Rule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.query = source["query"];
	        this.value = source["value"];
	        this.response = source["response"];
	        this.disabled = source["disabled"];
	    }
	}

}

