package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A Claude Code plugin's slash commands (#6137, bolin12) reach Claude
// Code as Claude Code names them, /<plugin>:<name>: the manifest's
// commands in place of commands/, the plugin's folder put in for
// ${CLAUDE_PLUGIN_ROOT}, the front matter as written, a manifest map's
// fields over the file's. No other agent is given them, a file of the
// user's own at that path is left as it is, an update takes a gone
// command back, and none is written while Claude Code loads the plugin
// itself.
func TestPluginSlashCommands(t *testing.T) {
	h := sandbox(t)
	pluginAgents(t, h)
	write(t, filepath.Join(h, ".config/opencode/opencode.json"), "{}\n")
	src := filepath.Join(t.TempDir(), "deploy")
	write(t, filepath.Join(src, ".claude-plugin/plugin.json"), `{"name":"deploy-tools","version":"1.0.0","commands":{
	  "status":{"source":"./cmds/status.md","argumentHint":"[env]"},
	  "about":{"content":"Explain what deploy-tools provides.","description":"Describe this plugin"},
	  "../x":{"content":"no"}
	},"skills":["./skills"]}`)
	write(t, filepath.Join(src, "cmds/status.md"), "---\ndescription: Show the status\nallowed-tools: Bash(kubectl get:*)\n---\nRun ${CLAUDE_PLUGIN_ROOT}/bin/status $ARGUMENTS[0]\n")
	write(t, filepath.Join(src, "cmds/run.md"), "---\ndescription: Run\n---\nRun ${CLAUDE_PLUGIN_ROOT}/bin/run\n")
	// the manifest names its commands, so commands/ isn't read
	write(t, filepath.Join(src, "commands/old.md"), "Old\n")
	write(t, filepath.Join(src, "skills/check/SKILL.md"), "---\nname: check\ndescription: Checks\n---\nCheck.\n")
	// the user's own file where one of them would go
	write(t, filepath.Join(h, ".claude/commands/deploy-tools/about.md"), "mine\n")

	res, err := InstallPlugins(src, nil, []string{"claude", "opencode"})
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(Dir(), "plugins", "deploy-tools")
	cmds := filepath.Join(h, ".claude/commands/deploy-tools")
	got := read(t, filepath.Join(cmds, "status.md"))
	for _, want := range []string{`argument-hint: "[env]"`, `allowed-tools: "Bash(kubectl get:*)"`, `description: "Show the status"`, "Run " + root + "/bin/status $ARGUMENTS[0]"} {
		if !strings.Contains(got, want) {
			t.Errorf("status.md lacks %q:\n%s", want, got)
		}
	}
	gone(t, filepath.Join(cmds, "old.md"))
	gone(t, filepath.Join(cmds, "run.md"))
	if got := read(t, filepath.Join(cmds, "about.md")); got != "mine\n" {
		t.Errorf("the user's own about.md was written over: %q", got)
	}
	said := ""
	for _, p := range res.Problems {
		said += p.What + ": " + p.Error + "\n"
	}
	if !strings.Contains(said, "command:deploy-tools:about") {
		t.Errorf("the user's own file isn't named:\n%s", said)
	}
	gone(t, filepath.Join(h, ".config/opencode/commands/deploy-tools"))
	gone(t, filepath.Join(h, ".config/opencode/commands/status.md"))
	v := View0(t)
	var names []string
	for _, c := range v.Plugins[0].Commands {
		names = append(names, c.Name)
	}
	if strings.Join(names, ",") != "deploy-tools:about,deploy-tools:status" {
		t.Errorf("the plugin's commands: %v", names)
	}
	left := ""
	for _, l := range v.Plugins[0].Left {
		left += l.What + "\n"
	}
	if !strings.Contains(left, "../x") {
		t.Errorf("a name that leaves the folder isn't in Left:\n%s", left)
	}

	// the only problem left is the user's own about.md
	run := func(r *Result, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range r.Problems {
			if p.What != "command:deploy-tools:about" {
				t.Errorf("problem: %+v", p)
			}
		}
	}

	// the folder's own commands, after an update: status goes, run comes
	write(t, filepath.Join(src, ".claude-plugin/plugin.json"), `{"name":"deploy-tools","version":"1.1.0","commands":"./cmds/run.md"}`)
	run(UpdatePlugin("deploy-tools"))
	gone(t, filepath.Join(cmds, "status.md"))
	if got := read(t, filepath.Join(cmds, "run.md")); !strings.Contains(got, "Run "+root+"/bin/run") || !strings.Contains(got, "description: Run") {
		t.Errorf("run.md after the update:\n%s", got)
	}

	// Claude Code loads it itself: magpie's copy goes
	claudeOn(t, filepath.Join(h, ".claude/settings.json"), "deploy-tools@deploy")
	run(Sync())
	gone(t, filepath.Join(cmds, "run.md"))
	if got := read(t, filepath.Join(cmds, "about.md")); got != "mine\n" {
		t.Errorf("the user's own about.md: %q", got)
	}

	// and removed
	claudeOn(t, filepath.Join(h, ".claude/settings.json"))
	run(Sync())
	there(t, filepath.Join(cmds, "run.md"))
	run(RemovePlugin("deploy-tools"))
	gone(t, filepath.Join(cmds, "run.md"))
	if _, err := os.Stat(filepath.Join(cmds, "about.md")); err != nil {
		t.Errorf("the user's own file went with the plugin: %v", err)
	}
}

func releasePlugin(t *testing.T) string {
	t.Helper()
	src := filepath.Join(t.TempDir(), "release")
	write(t, filepath.Join(src, ".claude-plugin/plugin.json"), `{"name":"release"}`)
	write(t, filepath.Join(src, "skills/check/SKILL.md"), "---\nname: check\ndescription: Check the build\n---\nCheck it.\n")
	return src
}

// An update can leave a plugin with just a command (#9206). Change its
// text too: the previous command still on disk must not count as an update.
func TestPluginUpdateToCommandsOnly(t *testing.T) {
	h := sandbox(t)
	pluginAgents(t, h)
	src := releasePlugin(t)
	command := filepath.Join(src, "commands/ship.md")
	write(t, command, "Ship the build.\n")
	ok(t)(InstallPlugins(src, nil, []string{"claude"}))
	claude := filepath.Join(h, ".claude")
	deployed := filepath.Join(claude, "commands/release/ship.md")
	there(t, filepath.Join(claude, "skills/check/SKILL.md"))
	there(t, deployed)

	if err := os.Remove(filepath.Join(src, "skills/check/SKILL.md")); err != nil {
		t.Fatal(err)
	}
	const updated = "Ship the signed build.\n"
	write(t, command, updated)
	ok(t)(UpdatePlugin("release"))
	l := mustLoad(t)
	p := l.plugin("release")
	if p == nil || len(p.Commands) != 1 || p.Commands[0].Name != "release:ship" {
		t.Fatalf("expected only release:ship after update, got %+v", p)
	}
	if len(p.Skills) != 0 || l.skill("check") != nil {
		t.Error("the removed skill is still in the library")
	}
	for _, path := range []string{filepath.Join(pluginDir("release"), "commands/ship.md"), deployed} {
		if got := read(t, path); got != updated {
			t.Errorf("%s after update: got %q, want %q", path, got, updated)
		}
	}
	gone(t, filepath.Join(claude, "skills/check/SKILL.md"))
	ok(t)(RemovePlugin("release"))
	gone(t, deployed)
	gone(t, pluginDir("release"))
}

// A skipped skill makes the old empty check return a clash instead of
// panicking. It must not prevent a usable command from being installed.
func TestPluginCommandSurvivesSkillClash(t *testing.T) {
	h := sandbox(t)
	pluginAgents(t, h)
	src := releasePlugin(t)
	names := []string{"check", "release-check"}
	for _, name := range names {
		write(t, filepath.Join(skillDir(name), "SKILL.md"), "Mine\n")
	}
	if _, err := InstallPlugins(src, nil, []string{"claude"}); err == nil || !strings.Contains(err.Error(), "skill check") {
		t.Fatalf("expected the conflicting skill to be named: %v", err)
	}

	write(t, filepath.Join(src, "commands/ship.md"), "Ship it.\n")
	res := ok(t)(InstallPlugins(src, nil, []string{"claude"}))
	if len(res.Skipped) != 1 || !strings.Contains(res.Skipped[0].Error, "skill check") {
		t.Fatalf("expected only the skill to be skipped: %+v", res.Skipped)
	}
	there(t, filepath.Join(h, ".claude/commands/release/ship.md"))
	for _, name := range names {
		if got := read(t, filepath.Join(skillDir(name), "SKILL.md")); got != "Mine\n" {
			t.Errorf("the existing skill %s changed: %q", name, got)
		}
	}
}
