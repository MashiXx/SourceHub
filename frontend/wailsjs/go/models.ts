export namespace app {
	
	export class ConsoleLine {
	    seq: number;
	    proc: number;
	    repoId: string;
	    kind: string;
	    text: string;
	    class: string;
	    user: boolean;
	    code: number;
	    millis: number;
	    time: number;
	
	    static createFrom(source: any = {}) {
	        return new ConsoleLine(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.seq = source["seq"];
	        this.proc = source["proc"];
	        this.repoId = source["repoId"];
	        this.kind = source["kind"];
	        this.text = source["text"];
	        this.class = source["class"];
	        this.user = source["user"];
	        this.code = source["code"];
	        this.millis = source["millis"];
	        this.time = source["time"];
	    }
	}
	export class CredentialInfo {
	    viaStdin: boolean;
	
	    static createFrom(source: any = {}) {
	        return new CredentialInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.viaStdin = source["viaStdin"];
	    }
	}
	export class GitHubRepoList {
	    repos: github.Repo[];
	    capped: boolean;
	
	    static createFrom(source: any = {}) {
	        return new GitHubRepoList(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.repos = this.convertValues(source["repos"], github.Repo);
	        this.capped = source["capped"];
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
	export class GitHubState {
	    connected: boolean;
	    account: github.Account;
	    savedLogin: string;
	
	    static createFrom(source: any = {}) {
	        return new GitHubState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.connected = source["connected"];
	        this.account = this.convertValues(source["account"], github.Account);
	        this.savedLogin = source["savedLogin"];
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
	export class GitInfo {
	    ok: boolean;
	    version: string;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new GitInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.version = source["version"];
	        this.error = source["error"];
	    }
	}
	export class Layouts {
	    current: string;
	    saved: Record<string, string>;
	    backup: string;
	
	    static createFrom(source: any = {}) {
	        return new Layouts(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.current = source["current"];
	        this.saved = source["saved"];
	        this.backup = source["backup"];
	    }
	}
	export class ProjectView {
	    id: string;
	    path: string;
	    name: string;
	    kind: string;
	    group: string;
	    order: number;
	    missing: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ProjectView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.path = source["path"];
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.group = source["group"];
	        this.order = source["order"];
	        this.missing = source["missing"];
	    }
	}
	export class ProjectsState {
	    nav: string;
	    projects: ProjectView[];
	    groups: settings.ProjectGroup[];
	
	    static createFrom(source: any = {}) {
	        return new ProjectsState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.nav = source["nav"];
	        this.projects = this.convertValues(source["projects"], ProjectView);
	        this.groups = this.convertValues(source["groups"], settings.ProjectGroup);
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
	export class PropertyList {
	    values: Record<string, string>;
	    readOnly: string[];
	
	    static createFrom(source: any = {}) {
	        return new PropertyList(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.values = source["values"];
	        this.readOnly = source["readOnly"];
	    }
	}
	export class RepoInfo {
	    id: string;
	    name: string;
	    root: string;
	    kind: string;
	    capabilities: vcs.Capabilities;
	    generation: number;
	
	    static createFrom(source: any = {}) {
	        return new RepoInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.root = source["root"];
	        this.kind = source["kind"];
	        this.capabilities = this.convertValues(source["capabilities"], vcs.Capabilities);
	        this.generation = source["generation"];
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
	export class SettingsNotice {
	    backupPath: string;
	    readOnly: boolean;
	    readError: string;
	
	    static createFrom(source: any = {}) {
	        return new SettingsNotice(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.backupPath = source["backupPath"];
	        this.readOnly = source["readOnly"];
	        this.readError = source["readError"];
	    }
	}

}

export namespace github {
	
	export class Account {
	    login: string;
	    name: string;
	    avatarUrl: string;
	
	    static createFrom(source: any = {}) {
	        return new Account(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.login = source["login"];
	        this.name = source["name"];
	        this.avatarUrl = source["avatarUrl"];
	    }
	}
	export class Repo {
	    fullName: string;
	    name: string;
	    owner: string;
	    description: string;
	    private: boolean;
	    fork: boolean;
	    archived: boolean;
	    language: string;
	    stars: number;
	    updatedAt: number;
	    cloneUrl: string;
	    sshUrl: string;
	    defaultBranch: string;
	
	    static createFrom(source: any = {}) {
	        return new Repo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.fullName = source["fullName"];
	        this.name = source["name"];
	        this.owner = source["owner"];
	        this.description = source["description"];
	        this.private = source["private"];
	        this.fork = source["fork"];
	        this.archived = source["archived"];
	        this.language = source["language"];
	        this.stars = source["stars"];
	        this.updatedAt = source["updatedAt"];
	        this.cloneUrl = source["cloneUrl"];
	        this.sshUrl = source["sshUrl"];
	        this.defaultBranch = source["defaultBranch"];
	    }
	}

}

export namespace settings {
	
	export class Project {
	    path: string;
	    name: string;
	    kind: string;
	    group: string;
	    order: number;
	
	    static createFrom(source: any = {}) {
	        return new Project(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.group = source["group"];
	        this.order = source["order"];
	    }
	}
	export class ProjectGroup {
	    id: string;
	    name: string;
	    order: number;
	    collapsed: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ProjectGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.order = source["order"];
	        this.collapsed = source["collapsed"];
	    }
	}
	export class RecentRepo {
	    path: string;
	    name: string;
	    kind: string;
	    openedAt: number;
	
	    static createFrom(source: any = {}) {
	        return new RecentRepo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.openedAt = source["openedAt"];
	    }
	}
	export class Settings {
	    recent: RecentRepo[];
	    openTabs: string[];
	    kindChoice: Record<string, string>;
	    theme: string;
	    language: string;
	    githubLogin: string;
	    githubSSH: boolean;
	    projectNav: string;
	    projects: Project[];
	    groups: ProjectGroup[];
	    explorerPrefs: Record<string, Array<number>>;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.recent = this.convertValues(source["recent"], RecentRepo);
	        this.openTabs = source["openTabs"];
	        this.kindChoice = source["kindChoice"];
	        this.theme = source["theme"];
	        this.language = source["language"];
	        this.githubLogin = source["githubLogin"];
	        this.githubSSH = source["githubSSH"];
	        this.projectNav = source["projectNav"];
	        this.projects = this.convertValues(source["projects"], Project);
	        this.groups = this.convertValues(source["groups"], ProjectGroup);
	        this.explorerPrefs = source["explorerPrefs"];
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

export namespace vcs {
	
	export class BlameLine {
	    line: number;
	    text: string;
	    hash: string;
	    author: string;
	    time: number;
	    summary: string;
	    uncommitted: boolean;
	
	    static createFrom(source: any = {}) {
	        return new BlameLine(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.line = source["line"];
	        this.text = source["text"];
	        this.hash = source["hash"];
	        this.author = source["author"];
	        this.time = source["time"];
	        this.summary = source["summary"];
	        this.uncommitted = source["uncommitted"];
	    }
	}
	export class Branch {
	    name: string;
	    upstream: string;
	    hash: string;
	    remote: boolean;
	    current: boolean;
	    tag: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Branch(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.upstream = source["upstream"];
	        this.hash = source["hash"];
	        this.remote = source["remote"];
	        this.current = source["current"];
	        this.tag = source["tag"];
	    }
	}
	export class Capabilities {
	    staging: boolean;
	    stash: boolean;
	    rebase: boolean;
	    virtualStaging: boolean;
	    amend: boolean;
	    push: boolean;
	    fetch: boolean;
	    branches: boolean;
	    branchOps: boolean;
	    tags: boolean;
	    cleanup: boolean;
	    resolve: boolean;
	    lineStaging: boolean;
	    historyEdit: boolean;
	    interactiveRebase: boolean;
	    conflicts3: boolean;
	    blame: boolean;
	    fileHistory: boolean;
	    fileOps: boolean;
	    updateToRev: boolean;
	    ignore: boolean;
	    svnBranch: boolean;
	    svnMerge: boolean;
	    locks: boolean;
	    changelists: boolean;
	    properties: boolean;
	    submodules: boolean;
	    worktrees: boolean;
	    lfs: boolean;
	    remotes: boolean;
	    repoBrowser: boolean;
	    explorer: boolean;
	    explorerLastCommits: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Capabilities(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.staging = source["staging"];
	        this.stash = source["stash"];
	        this.rebase = source["rebase"];
	        this.virtualStaging = source["virtualStaging"];
	        this.amend = source["amend"];
	        this.push = source["push"];
	        this.fetch = source["fetch"];
	        this.branches = source["branches"];
	        this.branchOps = source["branchOps"];
	        this.tags = source["tags"];
	        this.cleanup = source["cleanup"];
	        this.resolve = source["resolve"];
	        this.lineStaging = source["lineStaging"];
	        this.historyEdit = source["historyEdit"];
	        this.interactiveRebase = source["interactiveRebase"];
	        this.conflicts3 = source["conflicts3"];
	        this.blame = source["blame"];
	        this.fileHistory = source["fileHistory"];
	        this.fileOps = source["fileOps"];
	        this.updateToRev = source["updateToRev"];
	        this.ignore = source["ignore"];
	        this.svnBranch = source["svnBranch"];
	        this.svnMerge = source["svnMerge"];
	        this.locks = source["locks"];
	        this.changelists = source["changelists"];
	        this.properties = source["properties"];
	        this.submodules = source["submodules"];
	        this.worktrees = source["worktrees"];
	        this.lfs = source["lfs"];
	        this.remotes = source["remotes"];
	        this.repoBrowser = source["repoBrowser"];
	        this.explorer = source["explorer"];
	        this.explorerLastCommits = source["explorerLastCommits"];
	    }
	}
	export class Commit {
	    hash: string;
	    shortHash: string;
	    parents: string[];
	    author: string;
	    email: string;
	    time: number;
	    subject: string;
	    body: string;
	    refs: string[];
	    path: string;
	    oldPath: string;
	
	    static createFrom(source: any = {}) {
	        return new Commit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hash = source["hash"];
	        this.shortHash = source["shortHash"];
	        this.parents = source["parents"];
	        this.author = source["author"];
	        this.email = source["email"];
	        this.time = source["time"];
	        this.subject = source["subject"];
	        this.body = source["body"];
	        this.refs = source["refs"];
	        this.path = source["path"];
	        this.oldPath = source["oldPath"];
	    }
	}
	export class ConflictSides {
	    path: string;
	    base: string;
	    ours: string;
	    theirs: string;
	    working: string;
	    hasBase: boolean;
	    hasOurs: boolean;
	    hasTheirs: boolean;
	    hasWorking: boolean;
	    binary: boolean;
	    workingHash: string;
	    operation: string;
	    oursLabel: string;
	    theirsLabel: string;
	
	    static createFrom(source: any = {}) {
	        return new ConflictSides(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.base = source["base"];
	        this.ours = source["ours"];
	        this.theirs = source["theirs"];
	        this.working = source["working"];
	        this.hasBase = source["hasBase"];
	        this.hasOurs = source["hasOurs"];
	        this.hasTheirs = source["hasTheirs"];
	        this.hasWorking = source["hasWorking"];
	        this.binary = source["binary"];
	        this.workingHash = source["workingHash"];
	        this.operation = source["operation"];
	        this.oursLabel = source["oursLabel"];
	        this.theirsLabel = source["theirsLabel"];
	    }
	}
	export class DiffRequest {
	    path: string;
	    oldPath: string;
	    staged: boolean;
	    commit: string;
	    knownImageKey: string;
	
	    static createFrom(source: any = {}) {
	        return new DiffRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.oldPath = source["oldPath"];
	        this.staged = source["staged"];
	        this.commit = source["commit"];
	        this.knownImageKey = source["knownImageKey"];
	    }
	}
	export class ExplorerEntry {
	    path: string;
	    dir: boolean;
	    local: string;
	    lastRev: string;
	    author: string;
	    lockOwner: string;
	    size: number;
	
	    static createFrom(source: any = {}) {
	        return new ExplorerEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.dir = source["dir"];
	        this.local = source["local"];
	        this.lastRev = source["lastRev"];
	        this.author = source["author"];
	        this.lockOwner = source["lockOwner"];
	        this.size = source["size"];
	    }
	}
	export class ExplorerRemote {
	    path: string;
	    state: string;
	    rev: string;
	
	    static createFrom(source: any = {}) {
	        return new ExplorerRemote(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.state = source["state"];
	        this.rev = source["rev"];
	    }
	}
	export class ExplorerSnapshot {
	    entries: ExplorerEntry[];
	    truncated: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ExplorerSnapshot(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.entries = this.convertValues(source["entries"], ExplorerEntry);
	        this.truncated = source["truncated"];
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
	export class FileChange {
	    path: string;
	    oldPath: string;
	    kind: string;
	    staged: boolean;
	    changelist: string;
	    lockOwner: string;
	
	    static createFrom(source: any = {}) {
	        return new FileChange(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.oldPath = source["oldPath"];
	        this.kind = source["kind"];
	        this.staged = source["staged"];
	        this.changelist = source["changelist"];
	        this.lockOwner = source["lockOwner"];
	    }
	}
	export class FileDiff {
	    path: string;
	    old: string;
	    new: string;
	    binary: boolean;
	    tooLarge: boolean;
	    notUtf8: boolean;
	    notRegular: boolean;
	    oldImage: string;
	    newImage: string;
	    imageKey: string;
	    imageUnchanged: boolean;
	
	    static createFrom(source: any = {}) {
	        return new FileDiff(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.old = source["old"];
	        this.new = source["new"];
	        this.binary = source["binary"];
	        this.tooLarge = source["tooLarge"];
	        this.notUtf8 = source["notUtf8"];
	        this.notRegular = source["notRegular"];
	        this.oldImage = source["oldImage"];
	        this.newImage = source["newImage"];
	        this.imageKey = source["imageKey"];
	        this.imageUnchanged = source["imageUnchanged"];
	    }
	}
	export class FileLock {
	    path: string;
	    owner: string;
	    mine: boolean;
	
	    static createFrom(source: any = {}) {
	        return new FileLock(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.owner = source["owner"];
	        this.mine = source["mine"];
	    }
	}
	export class GraphLane {
	    id: string;
	    kind: string;
	    name: string;
	    base: string;
	
	    static createFrom(source: any = {}) {
	        return new GraphLane(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.name = source["name"];
	        this.base = source["base"];
	    }
	}
	export class GraphNode {
	    rev: number;
	    lane: string;
	    kind: string;
	    author: string;
	    time: number;
	    message: string;
	    from: string;
	    fromRev: number;
	    revs: string;
	    head: boolean;
	
	    static createFrom(source: any = {}) {
	        return new GraphNode(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rev = source["rev"];
	        this.lane = source["lane"];
	        this.kind = source["kind"];
	        this.author = source["author"];
	        this.time = source["time"];
	        this.message = source["message"];
	        this.from = source["from"];
	        this.fromRev = source["fromRev"];
	        this.revs = source["revs"];
	        this.head = source["head"];
	    }
	}
	export class LFSInfo {
	    installed: boolean;
	    tracked: string[];
	    files: number;
	
	    static createFrom(source: any = {}) {
	        return new LFSInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.installed = source["installed"];
	        this.tracked = source["tracked"];
	        this.files = source["files"];
	    }
	}
	export class LogQuery {
	    skip: number;
	    limit: number;
	    search: string;
	    searchKind: string;
	    all: boolean;
	
	    static createFrom(source: any = {}) {
	        return new LogQuery(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.skip = source["skip"];
	        this.limit = source["limit"];
	        this.search = source["search"];
	        this.searchKind = source["searchKind"];
	        this.all = source["all"];
	    }
	}
	export class MergeEntry {
	    action: string;
	    props: string;
	    path: string;
	
	    static createFrom(source: any = {}) {
	        return new MergeEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.action = source["action"];
	        this.props = source["props"];
	        this.path = source["path"];
	    }
	}
	export class MergeOptions {
	    noFF: boolean;
	    squash: boolean;
	
	    static createFrom(source: any = {}) {
	        return new MergeOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.noFF = source["noFF"];
	        this.squash = source["squash"];
	    }
	}
	export class RebaseItem {
	    hash: string;
	    subject: string;
	    action: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new RebaseItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hash = source["hash"];
	        this.subject = source["subject"];
	        this.action = source["action"];
	        this.message = source["message"];
	    }
	}
	export class Remote {
	    name: string;
	    fetchUrl: string;
	    pushUrl: string;
	
	    static createFrom(source: any = {}) {
	        return new Remote(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.fetchUrl = source["fetchUrl"];
	        this.pushUrl = source["pushUrl"];
	    }
	}
	export class RemoteEntry {
	    name: string;
	    kind: string;
	    size: number;
	    rev: string;
	    author: string;
	    time: number;
	    lock: string;
	    url: string;
	
	    static createFrom(source: any = {}) {
	        return new RemoteEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.kind = source["kind"];
	        this.size = source["size"];
	        this.rev = source["rev"];
	        this.author = source["author"];
	        this.time = source["time"];
	        this.lock = source["lock"];
	        this.url = source["url"];
	    }
	}
	export class RevGraph {
	    lanes: GraphLane[];
	    nodes: GraphNode[];
	    truncated: boolean;
	    mergesPartial: boolean;
	    scanned: number;
	    oldest: number;
	
	    static createFrom(source: any = {}) {
	        return new RevGraph(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.lanes = this.convertValues(source["lanes"], GraphLane);
	        this.nodes = this.convertValues(source["nodes"], GraphNode);
	        this.truncated = source["truncated"];
	        this.mergesPartial = source["mergesPartial"];
	        this.scanned = source["scanned"];
	        this.oldest = source["oldest"];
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
	export class RevisionPath {
	    action: string;
	    kind: string;
	    path: string;
	    copyFromPath: string;
	    copyFromRev: number;
	    inSelection: boolean;
	
	    static createFrom(source: any = {}) {
	        return new RevisionPath(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.action = source["action"];
	        this.kind = source["kind"];
	        this.path = source["path"];
	        this.copyFromPath = source["copyFromPath"];
	        this.copyFromRev = source["copyFromRev"];
	        this.inSelection = source["inSelection"];
	    }
	}
	export class RevisionInfo {
	    commit: Commit;
	    paths: RevisionPath[];
	    selection: string;
	    morePaths: number;
	
	    static createFrom(source: any = {}) {
	        return new RevisionInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.commit = this.convertValues(source["commit"], Commit);
	        this.paths = this.convertValues(source["paths"], RevisionPath);
	        this.selection = source["selection"];
	        this.morePaths = source["morePaths"];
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
	
	export class SVNLayout {
	    repoRoot: string;
	    url: string;
	    relativeUrl: string;
	    revision: number;
	    standard: boolean;
	    kind: string;
	    name: string;
	    trunkUrl: string;
	    branchesUrl: string;
	    tagsUrl: string;
	
	    static createFrom(source: any = {}) {
	        return new SVNLayout(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.repoRoot = source["repoRoot"];
	        this.url = source["url"];
	        this.relativeUrl = source["relativeUrl"];
	        this.revision = source["revision"];
	        this.standard = source["standard"];
	        this.kind = source["kind"];
	        this.name = source["name"];
	        this.trunkUrl = source["trunkUrl"];
	        this.branchesUrl = source["branchesUrl"];
	        this.tagsUrl = source["tagsUrl"];
	    }
	}
	export class Stash {
	    ref: string;
	    index: number;
	    hash: string;
	    message: string;
	    branch: string;
	    time: number;
	
	    static createFrom(source: any = {}) {
	        return new Stash(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ref = source["ref"];
	        this.index = source["index"];
	        this.hash = source["hash"];
	        this.message = source["message"];
	        this.branch = source["branch"];
	        this.time = source["time"];
	    }
	}
	export class Status {
	    branch: string;
	    upstream: string;
	    headShort: string;
	    detached: boolean;
	    noCommits: boolean;
	    ahead: number;
	    behind: number;
	    staged: FileChange[];
	    unstaged: FileChange[];
	    operation: string;
	    operationStep: string;
	    locks: FileLock[];
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.branch = source["branch"];
	        this.upstream = source["upstream"];
	        this.headShort = source["headShort"];
	        this.detached = source["detached"];
	        this.noCommits = source["noCommits"];
	        this.ahead = source["ahead"];
	        this.behind = source["behind"];
	        this.staged = this.convertValues(source["staged"], FileChange);
	        this.unstaged = this.convertValues(source["unstaged"], FileChange);
	        this.operation = source["operation"];
	        this.operationStep = source["operationStep"];
	        this.locks = this.convertValues(source["locks"], FileLock);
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
	export class Submodule {
	    path: string;
	    absPath: string;
	    hash: string;
	    state: string;
	    describe: string;
	
	    static createFrom(source: any = {}) {
	        return new Submodule(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.absPath = source["absPath"];
	        this.hash = source["hash"];
	        this.state = source["state"];
	        this.describe = source["describe"];
	    }
	}
	export class Worktree {
	    path: string;
	    head: string;
	    branch: string;
	    main: boolean;
	    detached: boolean;
	    bare: boolean;
	    locked: boolean;
	    prunable: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Worktree(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.head = source["head"];
	        this.branch = source["branch"];
	        this.main = source["main"];
	        this.detached = source["detached"];
	        this.bare = source["bare"];
	        this.locked = source["locked"];
	        this.prunable = source["prunable"];
	    }
	}

}

