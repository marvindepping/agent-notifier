package claude

import (
	"regexp"
	"strings"

	"github.com/marvindepping/agent-notifier/internal/agents"
	"github.com/marvindepping/agent-notifier/internal/event"
)

// A turn that ends while background work runs that will wake the session again is a pause,
// not the end of the task, so "done" is held back. Held: subagents, workflows, MCP tasks,
// monitors and background shells, except long-lived servers, watchers and log followers,
// which never end. Never held: internal post-turn work, teammates, cloud sessions,
// MCP-server monitors and live artifact watches, which may never wake the session.

var wakingTypes = map[string]bool{"subagent": true, "workflow": true, "MCP task": true, "monitor": true, "shell": true}

var (
	endedStatus   = regexp.MustCompile(`(?i)^(completed|failed|killed|cancell?ed|stopped)$`)
	artifactWatch = regexp.MustCompile(`^live updates for artifact `)
	longLived     = []*regexp.Regexp{
		regexp.MustCompile(`\b(npm|pnpm|yarn|bun)\s+(run\s+)?(-\S+\s+)*(dev|start|serve|preview|watch)(:[\w:-]+)?\b`),
		regexp.MustCompile(`\b(next|astro|nuxt|remix|wrangler|vercel|netlify)\s+dev\b`),
		regexp.MustCompile(`\b(functions|deno|npx|bunx)\s+serve\b`),
		regexp.MustCompile(`\bhttp-server\b|\bhttp\.server\b|\bngrok\b|\bcloudflared\b`),
		regexp.MustCompile(`--watch\b|:watch\b|(^|[\s;&|(])watch\s`),
		regexp.MustCompile(`\btail\b[^|;&]*\s-[a-zA-Z]*[fF]\b`),
		regexp.MustCompile(`\blogs\b[^|;&]*\s(-f|--follow)\b`),
		regexp.MustCompile(`\bsleep\s+infinity\b`),
	}
	// vite without a following "build" is a dev server.
	viteCall  = regexp.MustCompile(`(?:^|[\s;&|(])(?:npx\s+|bunx\s+)?vite(\s+\S+|\s*$)`)
	viteBuild = regexp.MustCompile(`^build\b`)
	// docker compose up stays attached unless -d/--detach follows in the same command.
	composeUp     = regexp.MustCompile(`\bdocker[\s-]compose\s+up\b([^|;&]*)`)
	composeDetach = regexp.MustCompile(`\s(-d|--detach)\b`)
	endlessLoop   = regexp.MustCompile(`\bwhile\s+(true|:)[\s;]`)
	loopExit      = regexp.MustCompile(`\b(break|exit)\b`)
	// Quoted text is data (grep patterns, echo), never the command that runs.
	quoted = regexp.MustCompile(`'[^']*'|"(?:[^"\\]|\\.)*"`)
)

// longLivedShell reports whether a background shell command is a server, watcher or
// follower that never ends on its own.
func longLivedShell(command string) bool {
	code := quoted.ReplaceAllString(command, "''")
	if endlessLoop.MatchString(code) && !loopExit.MatchString(code) {
		return true
	}
	for _, re := range longLived {
		if re.MatchString(code) {
			return true
		}
	}
	for _, m := range viteCall.FindAllStringSubmatch(code, -1) {
		if !viteBuild.MatchString(strings.TrimSpace(m[1])) {
			return true
		}
	}
	for _, m := range composeUp.FindAllStringSubmatch(code, -1) {
		if !composeDetach.MatchString(m[1]) {
			return true
		}
	}
	return false
}

// holdsDone reports whether a background task will wake the session again.
func holdsDone(task agents.BackgroundTask) bool {
	if !wakingTypes[task.Type] || endedStatus.MatchString(task.Status) {
		return false
	}
	switch task.Type {
	case "monitor":
		return task.Server == "" && !artifactWatch.MatchString(task.Description)
	case "shell":
		return task.Command != "" && !longLivedShell(task.Command)
	}
	return true
}

// HoldDone reports whether "done" must wait because background work will wake the session.
func HoldDone(tasks []agents.BackgroundTask) bool {
	for _, task := range tasks {
		if holdsDone(task) {
			return true
		}
	}
	return false
}

// DescribeTasks lists the tasks for the decisions log; '*' marks a task that holds "done".
func DescribeTasks(tasks []agents.BackgroundTask) string {
	parts := make([]string, 0, len(tasks))
	for _, task := range tasks {
		what := task.Command
		if what == "" {
			what = task.Description
		}
		what = event.Truncate(strings.Join(strings.Fields(what), " "), 90)
		mark := ""
		if holdsDone(task) {
			mark = "*"
		}
		parts = append(parts, mark+task.Type+":"+task.Status+":"+what)
	}
	return strings.Join(parts, " ; ")
}
