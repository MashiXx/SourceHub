package git

import "sourcehub/internal/execx"

// protocolArgs is the single transport allowlist for commands that fetch
// remote content (clone and submodule update). Everything is denied by default
// (blocks ext:: and other helpers a malicious .gitmodules could name), then
// https, http, ssh and git are allowed. file is allowed only as "user" for
// the top-level clone of a local path or file:// URL the user typed: git sets
// GIT_PROTOCOL_FROM_USER=0 for submodule clones, so file: stays refused there
// (CVE-2022-39253 class: a repo's .gitmodules pulling any local path).
// Submodule update passes allowFile=false and never allows file at all.
// fileProtocolOverride is a variable only so test fixtures can let clone
// fetch local file:// submodules ("always"); product code never sets it.
var fileProtocolOverride = ""

func protocolArgs(allowFile bool) []string {
	args := []string{"-c", "protocol.allow=never"}
	for _, p := range []string{"https", "http", "ssh", "git"} {
		args = append(args, "-c", "protocol."+p+".allow=always")
	}
	if fileProtocolOverride != "" {
		args = append(args, "-c", "protocol.file.allow="+fileProtocolOverride)
	} else if allowFile {
		args = append(args, "-c", "protocol.file.allow=user")
	}
	return args
}

// withProtocolEnv drops a GIT_ALLOW_PROTOCOL inherited from the user's
// environment: it takes precedence over protocol.*.allow config and could
// re-enable file (or ext) for submodules.
func withProtocolEnv(r execx.Runner) execx.Runner {
	r.Unset = append(append([]string{}, r.Unset...), "GIT_ALLOW_PROTOCOL")
	return r
}
