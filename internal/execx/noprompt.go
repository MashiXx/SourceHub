package execx

// NoPrompt returns r and the leading git arguments that keep a background git call from ever
// asking the user for credentials. Git falls back to an askpass program (GIT_ASKPASS,
// core.askPass, SSH_ASKPASS) before it checks GIT_TERMINAL_PROMPT, so those are emptied: an
// inherited editor askpass must never pop up a window. silent also makes Git Credential Manager
// fail instead of opening its sign-in window (GCM_INTERACTIVE, credential.interactive).
// The args go before the git subcommand.
func NoPrompt(r Runner, silent bool) (Runner, []string) {
	r.Env = append(append([]string{}, r.Env...), "GIT_ASKPASS=", "SSH_ASKPASS=")
	pre := []string{"-c", "core.askPass="}
	if silent {
		r.Env = append(r.Env, "GCM_INTERACTIVE=never")
		pre = append(pre, "-c", "credential.interactive=never")
	}
	return r, pre
}
