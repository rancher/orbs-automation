package clicfg

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func flags(m map[string]string) FlagLookup {
	return func(name string) (string, bool) {
		v, ok := m[name]
		return v, ok
	}
}

func TestEnvAndFlagNames(t *testing.T) {
	tests := []struct {
		key  string
		env  string
		flag string
	}{
		{"centralConfigDir", "GERO_CENTRAL_CONFIG_DIR", "central-config-dir"},
		{"output", "GERO_OUTPUT", "output"},
		{"upstream", "GERO_UPSTREAM", "upstream"},
		{"githubUser", "GERO_GITHUB_USER", "github-user"},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			assert.Equal(t, tt.env, EnvName(tt.key))
			assert.Equal(t, tt.flag, FlagName(tt.key))
		})
	}
}

func TestSourceString(t *testing.T) {
	assert.Equal(t, "default", SourceDefault.String())
	assert.Equal(t, "file", SourceFile.String())
	assert.Equal(t, "env", SourceEnv.String())
	assert.Equal(t, "flag", SourceFlag.String())
}

func TestLoadDefaults(t *testing.T) {
	s, err := Load(Inputs{})

	require.NoError(t, err)
	assert.Equal(t, OutputText, s.Output)
	assert.Empty(t, s.CentralConfigDir)
	assert.Empty(t, s.Upstream)
	assert.Equal(t, SourceDefault, s.Source("output"))
	assert.Equal(t, SourceDefault, s.Source("upstream"))
}

func TestLoadPrecedence(t *testing.T) {
	tests := []struct {
		name       string
		env        map[string]string
		flags      map[string]string
		wantRemote string
		wantSource Source
	}{
		{"nothing set", nil, nil, "", SourceDefault},
		{"env", map[string]string{"GERO_UPSTREAM": "rancher"}, nil, "rancher", SourceEnv},
		{"flag", nil, map[string]string{"upstream": "flagremote"}, "flagremote", SourceFlag},
		{"flag beats env", map[string]string{"GERO_UPSTREAM": "rancher"}, map[string]string{"upstream": "flagremote"}, "flagremote", SourceFlag},
		{"explicitly empty flag still counts as set", map[string]string{"GERO_UPSTREAM": "rancher"}, map[string]string{"upstream": ""}, "", SourceFlag},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := Load(Inputs{Getenv: env(tt.env), Flags: flags(tt.flags)})

			require.NoError(t, err)
			assert.Equal(t, tt.wantRemote, s.Upstream)
			assert.Equal(t, tt.wantSource, s.Source("upstream"))
		})
	}
}

func TestLoadOutputFromEnvAndFlag(t *testing.T) {
	s, err := Load(Inputs{Getenv: env(map[string]string{"GERO_OUTPUT": "json"})})
	require.NoError(t, err)
	assert.Equal(t, OutputJSON, s.Output)

	s, err = Load(Inputs{
		Getenv: env(map[string]string{"GERO_OUTPUT": "json"}),
		Flags:  flags(map[string]string{"output": "text"}),
	})
	require.NoError(t, err)
	assert.Equal(t, OutputText, s.Output)
}

func file(s string) io.Reader { return strings.NewReader(s) }

func TestLoadFileLayer(t *testing.T) {
	const yml = "upstream: fromfile\noutput: json\ncentralConfigDir: /etc/gero\n"

	s, err := Load(Inputs{UserFile: file(yml)})
	require.NoError(t, err)
	assert.Equal(t, "fromfile", s.Upstream)
	assert.Equal(t, OutputJSON, s.Output)
	assert.Equal(t, "/etc/gero", s.CentralConfigDir)
	assert.Equal(t, SourceFile, s.Source("upstream"))

	s, err = Load(Inputs{UserFile: file(yml), Getenv: env(map[string]string{"GERO_UPSTREAM": "fromenv"})})
	require.NoError(t, err)
	assert.Equal(t, "fromenv", s.Upstream)
	assert.Equal(t, SourceEnv, s.Source("upstream"))

	s, err = Load(Inputs{
		UserFile: file(yml),
		Getenv:   env(map[string]string{"GERO_UPSTREAM": "fromenv"}),
		Flags:    flags(map[string]string{"upstream": "fromflag"}),
	})
	require.NoError(t, err)
	assert.Equal(t, "fromflag", s.Upstream)
	assert.Equal(t, SourceFlag, s.Source("upstream"))
}

func TestLoadFileOnlyKeys(t *testing.T) {
	s, err := Load(Inputs{UserFile: file(`
fork: origin
githubUser: danpock
branchPrefix: dan/
pushTo: fork
repos:
  search:
    - /work/suse
  paths:
    rancher/rancher: /work/suse/rancher-src
  overrides:
    rancher/scc-operator:
      upstream: rancher
      pushTo: upstream
`)})

	require.NoError(t, err)
	assert.Equal(t, "origin", s.Fork)
	assert.Equal(t, "danpock", s.GitHubUser)
	assert.Equal(t, "dan/", s.BranchPrefix)
	assert.Equal(t, "fork", s.PushTo)
	assert.Equal(t, SourceFile, s.Source("pushTo"))
	assert.Equal(t, SourceFile, s.Source("fork"))
	assert.Equal(t, SourceDefault, s.Source("nonexistent"))
	assert.Equal(t, []string{"/work/suse"}, s.Repos.Search)
	assert.Equal(t, map[string]string{"rancher/rancher": "/work/suse/rancher-src"}, s.Repos.Paths)
	assert.Equal(t, map[string]RepoOverride{"rancher/scc-operator": {Upstream: "rancher", PushTo: "upstream"}}, s.Repos.Overrides)
}

func TestLoadEmptyFile(t *testing.T) {
	s, err := Load(Inputs{UserFile: file("")})

	require.NoError(t, err)
	assert.Equal(t, OutputText, s.Output)
}

func TestLoadFileErrors(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{"malformed", "upstream: [\n", "gero-test.yaml"},
		{"invalid output", "output: xml\n", "output"},
		{"relative centralConfigDir", "centralConfigDir: rel/dir\n", "absolute"},
		{"relative search path", "repos:\n  search: [rel]\n", "repos.search"},
		{"relative cloneRoot", "repos:\n  cloneRoot: rel\n", "repos.cloneRoot"},
		{"relative repo path", "repos:\n  paths:\n    rancher/rancher: rel\n", "repos.paths.rancher/rancher"},
		{"bad slug in paths", "repos:\n  paths:\n    rancher: /x\n", "owner/name"},
		{"bad slug in overrides", "repos:\n  overrides:\n    rancher:\n      upstream: u\n", "owner/name"},
		{"pushTo that is neither role", "pushTo: forks\n", "pushTo"},
		{"per-repo pushTo that is neither role", "repos:\n  overrides:\n    rancher/rancher:\n      pushTo: origin\n", "repos.overrides.rancher/rancher.pushTo"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(Inputs{UserFile: file(tt.yaml), UserFileName: "gero-test.yaml"})

			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestLoadValidatesOutputFromEnvAndFlag(t *testing.T) {
	_, err := Load(Inputs{Getenv: env(map[string]string{"GERO_OUTPUT": "xml"})})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "env")

	_, err = Load(Inputs{Flags: flags(map[string]string{"output": "xml"})})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "flag")
}

func TestLoadExpandsPaths(t *testing.T) {
	s, err := Load(Inputs{
		Home:     "/home/dan",
		Getenv:   env(map[string]string{"WORK": "/w"}),
		UserFile: file("centralConfigDir: ~/cfg\nrepos:\n  search: [\"$WORK/suse\", \"~\"]\n  paths:\n    rancher/rancher: ~/r\n"),
	})

	require.NoError(t, err)
	assert.Equal(t, "/home/dan/cfg", s.CentralConfigDir)
	assert.Equal(t, []string{"/w/suse", "/home/dan"}, s.Repos.Search)
	assert.Equal(t, "/home/dan/r", s.Repos.Paths["rancher/rancher"])
}

func TestLoadExpandsCloneRootAndKeepsItApartFromSearch(t *testing.T) {
	s, err := Load(Inputs{
		Home:     "/home/alice",
		Getenv:   env(map[string]string{"WORK": "/w"}),
		UserFile: file("repos:\n  search: [\"$WORK/suse\"]\n  cloneRoot: ~/src\n"),
	})

	require.NoError(t, err)
	assert.Equal(t, "/home/alice/src", s.Repos.CloneRoot)
	assert.Equal(t, []string{"/w/suse"}, s.Repos.Search, "the clone root is not added to the search directories")
}

func TestLoadCloneRootIsEmptyWhenNotSet(t *testing.T) {
	s, err := Load(Inputs{UserFile: file("repos:\n  search: [/w]\n")})

	require.NoError(t, err)
	assert.Empty(t, s.Repos.CloneRoot, "never inferred from the search directories")
}

func TestLoadCloneRootEnvBeatsTheFile(t *testing.T) {
	s, err := Load(Inputs{
		Home:     "/home/alice",
		Getenv:   env(map[string]string{"GERO_REPOS_CLONE_ROOT": "~/elsewhere"}),
		UserFile: file("repos:\n  cloneRoot: ~/src\n"),
	})

	require.NoError(t, err)
	assert.Equal(t, "/home/alice/elsewhere", s.Repos.CloneRoot)
	assert.Equal(t, SourceEnv, s.Source("repos.cloneRoot"))
}

func TestLoadCloneRootEnvAloneSetsItAndARelativeOneIsRefused(t *testing.T) {
	s, err := Load(Inputs{Getenv: env(map[string]string{"GERO_REPOS_CLONE_ROOT": "/c"})})

	require.NoError(t, err)
	assert.Equal(t, "/c", s.Repos.CloneRoot)

	_, err = Load(Inputs{Getenv: env(map[string]string{"GERO_REPOS_CLONE_ROOT": "rel/dir"})})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "GERO_REPOS_CLONE_ROOT")
}

func TestLoadTildeWithoutHome(t *testing.T) {
	_, err := Load(Inputs{UserFile: file("centralConfigDir: ~/cfg\n")})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "home")
}

func TestLoadExpandsFlagAndEnvPathsButAllowsRelative(t *testing.T) {
	s, err := Load(Inputs{Home: "/home/dan", Flags: flags(map[string]string{"central-config-dir": "~/cfg"})})
	require.NoError(t, err)
	assert.Equal(t, "/home/dan/cfg", s.CentralConfigDir)

	s, err = Load(Inputs{Getenv: env(map[string]string{"GERO_CENTRAL_CONFIG_DIR": "./config"})})
	require.NoError(t, err)
	assert.Equal(t, "./config", s.CentralConfigDir)
}

func TestInCI(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"empty environment", nil, false},
		{"CI=true", map[string]string{"CI": "true"}, true},
		{"GITHUB_ACTIONS=true", map[string]string{"GITHUB_ACTIONS": "true"}, true},
		{"CI=false", map[string]string{"CI": "false"}, false},
		{"GERO_CONTEXT=ci forces CI", map[string]string{"GERO_CONTEXT": "ci"}, true},
		{"GERO_CONTEXT=workstation beats CI=true", map[string]string{"GERO_CONTEXT": "workstation", "CI": "true"}, false},
		{"GERO_CONTEXT=workstation beats GITHUB_ACTIONS=true", map[string]string{"GERO_CONTEXT": "workstation", "GITHUB_ACTIONS": "true"}, false},
		{"GERO_CONTEXT=ci beats CI=false", map[string]string{"GERO_CONTEXT": "ci", "CI": "false"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := InCI(env(tt.env))

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestInCIRejectsUnknownContext(t *testing.T) {
	_, err := InCI(env(map[string]string{"GERO_CONTEXT": "laptop"}))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "GERO_CONTEXT")
	assert.Contains(t, err.Error(), `"laptop"`)
	assert.Contains(t, err.Error(), ContextCI)
	assert.Contains(t, err.Error(), ContextWorkstation)
}

func TestLoadRecordsContext(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"workstation by default", nil, false},
		{"CI=true", map[string]string{"CI": "true"}, true},
		{"GERO_CONTEXT=ci", map[string]string{"GERO_CONTEXT": "ci"}, true},
		{"GERO_CONTEXT=workstation beats CI=true", map[string]string{"GERO_CONTEXT": "workstation", "CI": "true"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := Load(Inputs{Getenv: env(tt.env)})

			require.NoError(t, err)
			assert.Equal(t, tt.want, s.CI)
		})
	}
}

func TestLoadRejectsUnknownContext(t *testing.T) {
	_, err := Load(Inputs{Getenv: env(map[string]string{"GERO_CONTEXT": "laptop"})})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "GERO_CONTEXT")
}

func TestOpenUserFileFollowsForcedContext(t *testing.T) {
	t.Run("workstation forced in a CI environment loads the file", func(t *testing.T) {
		home := writeUserFile(t)

		r, _, err := OpenUserFile(env(map[string]string{"CI": "true", "GERO_CONTEXT": "workstation"}), home)

		require.NoError(t, err)
		require.NotNil(t, r)
		defer r.Close()
	})

	t.Run("CI forced on a workstation ignores the file", func(t *testing.T) {
		home := writeUserFile(t)

		r, _, err := OpenUserFile(env(map[string]string{"GERO_CONTEXT": "ci"}), home)

		require.NoError(t, err)
		assert.Nil(t, r)
	})

	t.Run("unknown context is an error", func(t *testing.T) {
		_, _, err := OpenUserFile(env(map[string]string{"GERO_CONTEXT": "laptop"}), t.TempDir())

		require.Error(t, err)
		assert.Contains(t, err.Error(), "GERO_CONTEXT")
	})
}

func TestUserFilePath(t *testing.T) {
	tests := []struct {
		name         string
		env          map[string]string
		wantPath     string
		wantExplicit bool
	}{
		{"home default", nil, "/home/dan/.config/gero/config.yaml", false},
		{"xdg", map[string]string{"XDG_CONFIG_HOME": "/xdg"}, "/xdg/gero/config.yaml", false},
		{"explicit wins", map[string]string{"GERO_CONFIG": "/x/c.yaml", "XDG_CONFIG_HOME": "/xdg"}, "/x/c.yaml", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path, explicit := UserFilePath(env(tt.env), "/home/dan")

			assert.Equal(t, tt.wantPath, path)
			assert.Equal(t, tt.wantExplicit, explicit)
		})
	}
}

// writeUserFile makes a home directory whose user file sets upstream.
func writeUserFile(t *testing.T) (home string) {
	t.Helper()
	home = t.TempDir()
	dir := filepath.Join(home, ".config", "gero")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("upstream: x\n"), 0o600))
	return home
}

func TestOpenUserFile(t *testing.T) {
	t.Run("present at default path", func(t *testing.T) {
		home := writeUserFile(t)

		r, path, err := OpenUserFile(env(nil), home)

		require.NoError(t, err)
		require.NotNil(t, r)
		defer r.Close()
		assert.Equal(t, filepath.Join(home, ".config", "gero", "config.yaml"), path)
		b, err := io.ReadAll(r)
		require.NoError(t, err)
		assert.Equal(t, "upstream: x\n", string(b))
	})

	t.Run("absent at default path is fine", func(t *testing.T) {
		r, _, err := OpenUserFile(env(nil), t.TempDir())

		require.NoError(t, err)
		assert.Nil(t, r)
	})

	t.Run("CI ignores the default file", func(t *testing.T) {
		home := writeUserFile(t)

		r, _, err := OpenUserFile(env(map[string]string{"CI": "true"}), home)

		require.NoError(t, err)
		assert.Nil(t, r)
	})

	t.Run("CI honors explicit GERO_CONFIG", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "c.yaml")
		require.NoError(t, os.WriteFile(p, []byte("upstream: x\n"), 0o600))

		r, path, err := OpenUserFile(env(map[string]string{"CI": "true", "GERO_CONFIG": p}), t.TempDir())

		require.NoError(t, err)
		require.NotNil(t, r)
		defer r.Close()
		assert.Equal(t, p, path)
	})

	t.Run("explicit but missing is an error", func(t *testing.T) {
		_, _, err := OpenUserFile(env(map[string]string{"GERO_CONFIG": "/nope/c.yaml"}), t.TempDir())

		require.Error(t, err)
		assert.ErrorIs(t, err, os.ErrNotExist)
	})
}

func TestLoadAcceptsEnvOutput(t *testing.T) {
	s, err := Load(Inputs{Getenv: env(map[string]string{"GERO_OUTPUT": "env"})})
	require.NoError(t, err)
	assert.Equal(t, OutputEnv, s.Output)

	s, err = Load(Inputs{UserFile: file("output: env\n")})
	require.NoError(t, err)
	assert.Equal(t, OutputEnv, s.Output)
}

func TestLoadBotUser(t *testing.T) {
	t.Run("unset", func(t *testing.T) {
		s, err := Load(Inputs{Getenv: env(nil)})

		require.NoError(t, err)
		assert.Empty(t, s.BotUser)
	})

	t.Run("GERO_BOT_USER is the bot login", func(t *testing.T) {
		s, err := Load(Inputs{Getenv: env(map[string]string{"GERO_BOT_USER": "rancher-scc-bot[bot]"})})

		require.NoError(t, err)
		assert.Equal(t, "rancher-scc-bot[bot]", s.BotUser)
	})

	t.Run("the user file cannot set it", func(t *testing.T) {
		s, err := Load(Inputs{Getenv: env(nil), UserFile: strings.NewReader("botUser: someone\n"), UserFileName: "config.yaml"})

		require.NoError(t, err)
		assert.Empty(t, s.BotUser, "the key is ignored")
		require.Len(t, s.Warnings, 1)
		assert.Contains(t, s.Warnings[0], "botUser")
	})
}

func TestLoadDryRun(t *testing.T) {
	tests := []struct {
		name  string
		env   map[string]string
		flags map[string]string
		want  bool
		src   Source
	}{
		{"off by default", nil, nil, false, SourceDefault},
		{"the flag", nil, map[string]string{"dry-run": "true"}, true, SourceFlag},
		{"the env, true", map[string]string{"GERO_DRY_RUN": "true"}, nil, true, SourceEnv},
		{"the env, 1", map[string]string{"GERO_DRY_RUN": "1"}, nil, true, SourceEnv},
		{"the env, false", map[string]string{"GERO_DRY_RUN": "false"}, nil, false, SourceEnv},
		{"the flag beats the env, on", map[string]string{"GERO_DRY_RUN": "false"}, map[string]string{"dry-run": "true"}, true, SourceFlag},
		{"the flag beats the env, off", map[string]string{"GERO_DRY_RUN": "true"}, map[string]string{"dry-run": "false"}, false, SourceFlag},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := Load(Inputs{Getenv: env(tt.env), Flags: flags(tt.flags)})
			require.NoError(t, err)
			assert.Equal(t, tt.want, s.DryRun)
			assert.Equal(t, tt.src, s.Source("dryRun"))
		})
	}
}

func TestLoadDryRunRejectsAnythingElse(t *testing.T) {
	_, err := Load(Inputs{Getenv: env(map[string]string{"GERO_DRY_RUN": "maybe"})})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "dryRun")
	assert.Contains(t, err.Error(), "maybe")

	_, err = Load(Inputs{Flags: flags(map[string]string{"dry-run": "sometimes"})})
	require.Error(t, err)
}

func TestLoadDryRunIsNotAUserFileKey(t *testing.T) {
	s, err := Load(Inputs{UserFile: strings.NewReader("dryRun: true\n"), UserFileName: "config.yaml"})
	require.NoError(t, err)
	assert.False(t, s.DryRun, "a file that turned it on would turn it on for every run")
	require.Len(t, s.Warnings, 1)
	assert.Contains(t, s.Warnings[0], "dryRun")
}

func TestLoadNonInteractive(t *testing.T) {
	tests := []struct {
		name  string
		env   map[string]string
		flags map[string]string
		want  bool
		src   Source
	}{
		{"off by default", nil, nil, false, SourceDefault},
		{"the flag", nil, map[string]string{"non-interactive": "true"}, true, SourceFlag},
		{"the alias flag", nil, map[string]string{"yes": "true"}, true, SourceFlag},
		{"the env, true", map[string]string{"GERO_NON_INTERACTIVE": "true"}, nil, true, SourceEnv},
		{"the env, 1", map[string]string{"GERO_NON_INTERACTIVE": "1"}, nil, true, SourceEnv},
		{"the env, false", map[string]string{"GERO_NON_INTERACTIVE": "false"}, nil, false, SourceEnv},
		{"the flag beats the env, off", map[string]string{"GERO_NON_INTERACTIVE": "true"}, map[string]string{"yes": "false"}, false, SourceFlag},
		{"the flag beats the env, on", map[string]string{"GERO_NON_INTERACTIVE": "false"}, map[string]string{"non-interactive": "true"}, true, SourceFlag},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := Load(Inputs{Getenv: env(tt.env), Flags: flags(tt.flags)})
			require.NoError(t, err)
			assert.Equal(t, tt.want, s.NonInteractive)
			assert.Equal(t, tt.src, s.Source("nonInteractive"))
		})
	}
}

func TestLoadNonInteractiveRejectsAnythingElse(t *testing.T) {
	_, err := Load(Inputs{Getenv: env(map[string]string{"GERO_NON_INTERACTIVE": "maybe"})})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "nonInteractive")
	assert.Contains(t, err.Error(), "maybe")
}

func TestLoadNonInteractiveIsNotAUserFileKey(t *testing.T) {
	s, err := Load(Inputs{UserFile: strings.NewReader("nonInteractive: true\n"), UserFileName: "config.yaml"})
	require.NoError(t, err)
	assert.False(t, s.NonInteractive, "a file that turned it on would answer yes to every question")
	require.Len(t, s.Warnings, 1)
	assert.Contains(t, s.Warnings[0], "nonInteractive")
}

func TestLoadSign(t *testing.T) {
	for _, k := range []struct {
		key, env string
		get      func(Settings) *bool
	}{
		{"signCommits", "GERO_SIGN_COMMITS", func(s Settings) *bool { return s.SignCommits }},
		{"signTags", "GERO_SIGN_TAGS", func(s Settings) *bool { return s.SignTags }},
	} {
		on, off := true, false
		tests := []struct {
			name string
			file string
			env  map[string]string
			want *bool
			src  Source
		}{
			{"left to git by default", "", nil, nil, SourceDefault},
			{"the file", k.key + ": true\n", nil, &on, SourceFile},
			{"the file, off", k.key + ": false\n", nil, &off, SourceFile},
			{"the env", "", map[string]string{k.env: "true"}, &on, SourceEnv},
			{"the env, off", "", map[string]string{k.env: "false"}, &off, SourceEnv},
			{"the env beats the file, off", k.key + ": true\n", map[string]string{k.env: "false"}, &off, SourceEnv},
			{"the env beats the file, on", k.key + ": false\n", map[string]string{k.env: "1"}, &on, SourceEnv},
		}
		for _, tt := range tests {
			t.Run(k.key+" "+tt.name, func(t *testing.T) {
				in := Inputs{Getenv: env(tt.env)}
				if tt.file != "" {
					in.UserFile, in.UserFileName = strings.NewReader(tt.file), "config.yaml"
				}
				s, err := Load(in)
				require.NoError(t, err)
				assert.Equal(t, tt.want, k.get(s))
				assert.Equal(t, tt.src, s.Source(k.key))
			})
		}
	}
}

func TestLoadSignKeysAreSetApart(t *testing.T) {
	s, err := Load(Inputs{Getenv: env(map[string]string{"GERO_SIGN_TAGS": "true"})})
	require.NoError(t, err)
	assert.Nil(t, s.SignCommits, "signing tags says nothing of commits")
	require.NotNil(t, s.SignTags)
	assert.True(t, *s.SignTags)
}

func TestLoadSignRejectsAnythingElse(t *testing.T) {
	for key, name := range map[string]string{"GERO_SIGN_COMMITS": "signCommits", "GERO_SIGN_TAGS": "signTags"} {
		_, err := Load(Inputs{Getenv: env(map[string]string{key: "sometimes"})})
		require.Error(t, err)
		assert.Contains(t, err.Error(), name)
		assert.Contains(t, err.Error(), "sometimes")
	}
}

func TestStatePath(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		home string
		want string
	}{
		{"home default", nil, "/home/dan", "/home/dan/.local/state/gero/repl_history"},
		{"xdg", map[string]string{"XDG_STATE_HOME": "/xdg"}, "/home/dan", "/xdg/gero/repl_history"},
		{"xdg without a home", map[string]string{"XDG_STATE_HOME": "/xdg"}, "", "/xdg/gero/repl_history"},
		{"the config home is not the state home", map[string]string{"XDG_CONFIG_HOME": "/cfg"}, "/home/dan", "/home/dan/.local/state/gero/repl_history"},
		{"nowhere to put it", nil, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, StatePath(env(tt.env), tt.home, "repl_history"))
		})
	}
}

func TestLoadOfflineIsTheEnvironmentVariableAndNeverTheFile(t *testing.T) {
	s, err := Load(Inputs{})
	require.NoError(t, err)
	assert.False(t, s.Offline)

	s, err = Load(Inputs{Getenv: env(map[string]string{"GERO_OFFLINE": "true"})})
	require.NoError(t, err)
	assert.True(t, s.Offline)

	s, err = Load(Inputs{Getenv: env(map[string]string{"GERO_OFFLINE": "false"}), UserFile: file("offline: true\n")})
	require.NoError(t, err)
	assert.False(t, s.Offline, "a user file cannot turn the network off for every command")

	_, err = Load(Inputs{Getenv: env(map[string]string{"GERO_OFFLINE": "sometimes"})})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "offline")
	assert.Contains(t, err.Error(), "sometimes")
}

func TestCacheDir(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		home string
		want string
	}{
		{"home default", nil, "/home/dan", "/home/dan/.cache/gero"},
		{"xdg", map[string]string{"XDG_CACHE_HOME": "/xdg"}, "/home/dan", "/xdg/gero"},
		{"xdg without a home", map[string]string{"XDG_CACHE_HOME": "/xdg"}, "", "/xdg/gero"},
		{"the state home is not the cache home", map[string]string{"XDG_STATE_HOME": "/st"}, "/home/dan", "/home/dan/.cache/gero"},
		{"nowhere to put it", nil, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, CacheDir(env(tt.env), tt.home))
		})
	}
}

func TestEnvNameOfADottedKeyUsesUnderscores(t *testing.T) {
	assert.Equal(t, "GERO_REPL_PROMPT", EnvName("repl.prompt"))
	assert.Equal(t, "repl-prompt", FlagName("repl.prompt"))
	assert.Equal(t, "GERO_CENTRAL_CONFIG_DIR", EnvName("centralConfigDir"), "the rule for the others is as it was")
}

func TestReplPromptDefaultsToTheDefaultTemplate(t *testing.T) {
	s, err := Load(Inputs{})

	require.NoError(t, err)
	assert.Equal(t, DefaultReplPrompt, s.ReplPrompt)
	assert.Equal(t, "gero{project: (%s)}> ", s.ReplPrompt)
	assert.Equal(t, SourceDefault, s.Source("repl.prompt"))
}

func TestReplPromptPrecedence(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		file string
		want string
		src  Source
	}{
		{"file", nil, "repl:\n  prompt: \"{dir}$ \"\n", "{dir}$ ", SourceFile},
		{"env beats file", map[string]string{"GERO_REPL_PROMPT": "{path}> "}, "repl:\n  prompt: \"{dir}$ \"\n", "{path}> ", SourceEnv},
		{"env alone", map[string]string{"GERO_REPL_PROMPT": "> "}, "", "> ", SourceEnv},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := Inputs{Getenv: env(tt.env)}
			if tt.file != "" {
				in.UserFile = strings.NewReader(tt.file)
			}

			s, err := Load(in)

			require.NoError(t, err)
			assert.Equal(t, tt.want, s.ReplPrompt)
			assert.Equal(t, tt.src, s.Source("repl.prompt"))
		})
	}
}

// The template is checked when the REPL starts, so a bad one does not make every
// command fail to load its settings.
func TestAnInvalidPromptTemplateDoesNotFailLoad(t *testing.T) {
	_, err := Load(Inputs{Getenv: env(map[string]string{"GERO_REPL_PROMPT": "{nonsense"})})

	assert.NoError(t, err)
}

func TestTheUserFileStillWarnsOfUnknownKeysUnderRepl(t *testing.T) {
	s, err := Load(Inputs{UserFile: strings.NewReader("repl:\n  promt: x\n")})

	require.NoError(t, err)
	require.Len(t, s.Warnings, 1)
	assert.Contains(t, s.Warnings[0], "promt")
}

func TestLoadUnknownKeysAreWarningsAndTheValidKeysStillLoad(t *testing.T) {
	s, err := Load(Inputs{
		UserFile:     file("centralConfigDir: /cfg\nupstrem: x\nrepos:\n  search: [/w]\n  cloneDir: /c\n"),
		UserFileName: "gero-test.yaml",
	})

	require.NoError(t, err)
	assert.Equal(t, "/cfg", s.CentralConfigDir)
	assert.Equal(t, []string{"/w"}, s.Repos.Search)
	require.Len(t, s.Warnings, 2)
	assert.Contains(t, s.Warnings[0], "gero-test.yaml")
	assert.Contains(t, s.Warnings[0], "line 2")
	assert.Contains(t, s.Warnings[0], "upstrem")
	assert.Contains(t, s.Warnings[1], "line 5")
	assert.Contains(t, s.Warnings[1], "cloneDir")
}

func TestLoadAnInvalidValueStillFailsWithAnUnknownKeyBesideIt(t *testing.T) {
	_, err := Load(Inputs{UserFile: file("upstrem: x\noutput: xml\n"), UserFileName: "gero-test.yaml"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "output")
}

func TestLoadAWrongTypeStillFails(t *testing.T) {
	_, err := Load(Inputs{UserFile: file("repos:\n  search: not-a-list\n"), UserFileName: "gero-test.yaml"})

	require.Error(t, err)
}

func TestLoadNoWarningsForAGoodFile(t *testing.T) {
	s, err := Load(Inputs{UserFile: file("output: json\n")})

	require.NoError(t, err)
	assert.Empty(t, s.Warnings)
}

func TestLoadConfigSource(t *testing.T) {
	tests := []struct {
		name       string
		env        map[string]string
		flags      map[string]string
		want       string
		wantSource Source
	}{
		{"default is auto", nil, nil, ConfigSourceAuto, SourceDefault},
		{"env", map[string]string{"GERO_CONFIG_SOURCE": "bundle"}, nil, ConfigSourceBundle, SourceEnv},
		{"flag", nil, map[string]string{"config-source": "dir"}, ConfigSourceDir, SourceFlag},
		{"flag beats env", map[string]string{"GERO_CONFIG_SOURCE": "bundle"}, map[string]string{"config-source": "dir"}, ConfigSourceDir, SourceFlag},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := Load(Inputs{Getenv: env(tt.env), Flags: flags(tt.flags)})

			require.NoError(t, err)
			assert.Equal(t, tt.want, s.ConfigSource)
			assert.Equal(t, tt.wantSource, s.Source("configSource"))
		})
	}
}

func TestLoadRejectsAConfigSourceThatIsNotOne(t *testing.T) {
	_, err := Load(Inputs{Getenv: env(map[string]string{"GERO_CONFIG_SOURCE": "cloud"})})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "configSource")
	assert.Contains(t, err.Error(), "cloud")

	_, err = Load(Inputs{Flags: flags(map[string]string{"config-source": "cloud"})})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "flag")
}

func TestLoadConfigSourceFromTheFileEnvAndFlag(t *testing.T) {
	tests := []struct {
		name       string
		file       string
		env        map[string]string
		flags      map[string]string
		want       string
		wantSource Source
	}{
		{"file", "configSource: bundle\n", nil, nil, ConfigSourceBundle, SourceFile},
		{"env beats the file", "configSource: bundle\n", map[string]string{"GERO_CONFIG_SOURCE": "dir"}, nil, ConfigSourceDir, SourceEnv},
		{"flag beats env and file", "configSource: bundle\n", map[string]string{"GERO_CONFIG_SOURCE": "auto"}, map[string]string{"config-source": "dir"}, ConfigSourceDir, SourceFlag},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := Load(Inputs{UserFile: file(tt.file), UserFileName: "gero.yaml", Getenv: env(tt.env), Flags: flags(tt.flags)})

			require.NoError(t, err)
			assert.Equal(t, tt.want, s.ConfigSource)
			assert.Equal(t, tt.wantSource, s.Source("configSource"))
			assert.Empty(t, s.Warnings)
		})
	}
}

func TestLoadRejectsAConfigSourceInTheFileThatIsNotOneAndNamesTheFileAndKey(t *testing.T) {
	_, err := Load(Inputs{UserFile: file("configSource: cloud\n"), UserFileName: "gero.yaml"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "gero.yaml")
	assert.Contains(t, err.Error(), "configSource")
	assert.Contains(t, err.Error(), "cloud")
}

func TestLoadBundleChannel(t *testing.T) {
	tests := []struct {
		name       string
		file       string
		env        map[string]string
		flags      map[string]string
		want       string
		wantSource Source
	}{
		{"default is auto", "", nil, nil, BundleChannelAuto, SourceDefault},
		{"file", "bundleChannel: stable\n", nil, nil, BundleChannelStable, SourceFile},
		{"env beats the file", "bundleChannel: stable\n", map[string]string{"GERO_BUNDLE_CHANNEL": "prerelease"}, nil, BundleChannelPrerelease, SourceEnv},
		{"flag beats env", "", map[string]string{"GERO_BUNDLE_CHANNEL": "prerelease"}, map[string]string{"bundle-channel": "stable"}, BundleChannelStable, SourceFlag},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := Load(Inputs{UserFile: file(tt.file), UserFileName: "gero.yaml", Getenv: env(tt.env), Flags: flags(tt.flags)})

			require.NoError(t, err)
			assert.Equal(t, tt.want, s.BundleChannel)
			assert.Equal(t, tt.wantSource, s.Source("bundleChannel"))
		})
	}
}

func TestLoadRejectsABundleChannelThatIsNotOne(t *testing.T) {
	_, err := Load(Inputs{UserFile: file("bundleChannel: beta\n"), UserFileName: "gero.yaml"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "bundleChannel")

	_, err = Load(Inputs{Getenv: env(map[string]string{"GERO_BUNDLE_CHANNEL": "beta"})})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "(from env)")
}

func TestLoadBundleFileFromTheEnvAndFlagAndNeverTheFile(t *testing.T) {
	s, err := Load(Inputs{Home: "/home/dan", Getenv: env(map[string]string{"GERO_BUNDLE_FILE": "~/b.yaml"})})
	require.NoError(t, err)
	assert.Equal(t, "/home/dan/b.yaml", s.BundleFile)
	assert.Equal(t, SourceEnv, s.Source("bundleFile"))

	s, err = Load(Inputs{Getenv: env(map[string]string{"GERO_BUNDLE_FILE": "/env.yaml"}), Flags: flags(map[string]string{"bundle-file": "/flag.yaml"})})
	require.NoError(t, err)
	assert.Equal(t, "/flag.yaml", s.BundleFile)
	assert.Equal(t, SourceFlag, s.Source("bundleFile"))

	s, err = Load(Inputs{UserFile: file("bundleFile: /file.yaml\n"), UserFileName: "gero.yaml"})
	require.NoError(t, err)
	assert.Empty(t, s.BundleFile)
	require.Len(t, s.Warnings, 1)
	assert.Contains(t, s.Warnings[0], "bundleFile")
}

func TestMissingSearchIsTheEntriesThatAreNotDirectories(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a-file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	gone := filepath.Join(dir, "GitProject")

	got := Repos{Search: []string{dir, gone, file}}.MissingSearch()

	assert.Equal(t, []string{gone, file}, got)
	assert.Empty(t, Repos{}.MissingSearch())
}

func TestLoadTeam(t *testing.T) {
	tests := []struct {
		name       string
		file       string
		env        map[string]string
		flags      map[string]string
		want       string
		wantSource Source
	}{
		{"default is orbs", "", nil, nil, DefaultTeam, SourceDefault},
		{"file", "team: frameworks-team\n", nil, nil, "frameworks-team", SourceFile},
		{"env beats the file", "team: frameworks-team\n", map[string]string{"GERO_TEAM": "release-team"}, nil, "release-team", SourceEnv},
		{"flag beats env", "", map[string]string{"GERO_TEAM": "release-team"}, map[string]string{"team": "frameworks-team"}, "frameworks-team", SourceFlag},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := Load(Inputs{UserFile: file(tt.file), UserFileName: "gero.yaml", Getenv: env(tt.env), Flags: flags(tt.flags)})

			require.NoError(t, err)
			assert.Equal(t, tt.want, s.Team)
			assert.Equal(t, tt.wantSource, s.Source("team"))
		})
	}
}

func TestLoadRejectsATeamThatIsNotASlug(t *testing.T) {
	for name, in := range map[string]Inputs{
		"file, not lowercase": {UserFile: file("team: Frameworks\n"), UserFileName: "gero.yaml"},
		"file, a space":       {UserFile: file("team: \"a b\"\n"), UserFileName: "gero.yaml"},
		"env, shared":         {Getenv: env(map[string]string{"GERO_TEAM": TeamShared})},
		"flag, shared":        {Flags: flags(map[string]string{"team": TeamShared})},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Load(in)

			require.Error(t, err)
			assert.Contains(t, err.Error(), "team")
		})
	}
}

func TestAUserPrefixThatRepeatsTheKeyIsAWarning(t *testing.T) {
	s, err := Load(Inputs{Getenv: env(nil), UserFile: strings.NewReader("branchPrefix: \"dan/<% branch %>-\"\n"), UserFileName: "config.yaml"})

	require.NoError(t, err)
	assert.Equal(t, "dan/<% branch %>-", s.BranchPrefix, "it still renders")
	require.Len(t, s.Warnings, 1)
	assert.Contains(t, s.Warnings[0], "branchPrefix")
	assert.Contains(t, s.Warnings[0], "<% branch %>")
	assert.Contains(t, s.Warnings[0], "[branch-prefix-redundant-var]")
}

func TestAUserPrefixInBracesIsReadAndRewrittenWithAWarning(t *testing.T) {
	s, err := Load(Inputs{Getenv: env(nil), UserFile: strings.NewReader("branchPrefix: dan/{consumer}-\n"), UserFileName: "config.yaml"})

	require.NoError(t, err)
	assert.Equal(t, "dan/<% consumer %>-", s.BranchPrefix)
	require.Len(t, s.Warnings, 1)
	assert.Contains(t, s.Warnings[0], `write "dan/<% consumer %>-"`)
	assert.Contains(t, s.Warnings[0], "[branch-prefix-braces]")
}

func TestAUserPrefixInTagsHasNoBracesWarning(t *testing.T) {
	s, err := Load(Inputs{Getenv: env(nil), UserFile: strings.NewReader("branchPrefix: \"dan/<% consumer %>-\"\n"), UserFileName: "config.yaml"})

	require.NoError(t, err)
	assert.Equal(t, "dan/<% consumer %>-", s.BranchPrefix)
	assert.Empty(t, s.Warnings)
}

func TestAUserPrefixThatSaysNothingTwiceHasNoWarning(t *testing.T) {
	s, err := Load(Inputs{Getenv: env(nil), UserFile: strings.NewReader("branchPrefix: dan/\n"), UserFileName: "config.yaml"})

	require.NoError(t, err)
	assert.Empty(t, s.Warnings)
}

func TestDefaultBranchPrefixIsTheLoginAndASlash(t *testing.T) {
	s, err := Load(Inputs{Getenv: env(nil), UserFile: strings.NewReader("githubUser: alice\n")})

	require.NoError(t, err)
	assert.Equal(t, "alice/", s.DefaultBranchPrefix())
	assert.Empty(t, s.BranchPrefix, "the setting itself stays unset, so a project's prefix still applies")
}

func TestDefaultBranchPrefixIsEmptyWithoutALogin(t *testing.T) {
	s, err := Load(Inputs{Getenv: env(nil)})

	require.NoError(t, err)
	assert.Empty(t, s.DefaultBranchPrefix())
}

func TestLoadRefresh(t *testing.T) {
	tests := []struct {
		name string
		file string
		env  map[string]string
		want string
		src  Source
	}{
		{"off on a workstation by default", "", nil, RefreshOff, SourceDefault},
		{"conflict in CI by default", "", map[string]string{"GERO_CONTEXT": "ci"}, RefreshConflict, SourceDefault},
		{"the file", "refresh: stale\n", nil, RefreshStale, SourceFile},
		{"the env", "", map[string]string{"GERO_REFRESH": "always"}, RefreshAlways, SourceEnv},
		{"the env beats the file", "refresh: stale\n", map[string]string{"GERO_REFRESH": "off"}, RefreshOff, SourceEnv},
		{"the env beats CI's default", "", map[string]string{"GERO_CONTEXT": "ci", "GERO_REFRESH": "stale"}, RefreshStale, SourceEnv},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := Inputs{Getenv: env(tt.env)}
			if tt.file != "" {
				in.UserFile, in.UserFileName = strings.NewReader(tt.file), "config.yaml"
			}
			s, err := Load(in)
			require.NoError(t, err)
			assert.Equal(t, tt.want, s.Refresh)
			assert.Equal(t, tt.src, s.Source("refresh"))
		})
	}
}

func TestLoadRefreshRejectsAnythingElseNamingWhereItCameFrom(t *testing.T) {
	_, err := Load(Inputs{UserFile: strings.NewReader("refresh: true\n"), UserFileName: "config.yaml"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "refresh")
	assert.Contains(t, err.Error(), "config.yaml")

	_, err = Load(Inputs{Getenv: env(map[string]string{"GERO_REFRESH": "auto"})})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "GERO_REFRESH")
	assert.Contains(t, err.Error(), "auto")
}

func TestTheUserFilesBranchPrefixReadsOnlyTheTargetsNames(t *testing.T) {
	_, err := Load(Inputs{Getenv: env(nil), UserFile: strings.NewReader("branchPrefix: \"dan/<% source %>-\"\n"), UserFileName: "config.yaml"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "branchPrefix")
	assert.Contains(t, err.Error(), "source")

	_, err = Load(Inputs{Getenv: env(nil), UserFile: strings.NewReader("branchPrefix: \"dan/<% consumer %>-\"\n"), UserFileName: "config.yaml"})
	assert.NoError(t, err)

	_, err = Load(Inputs{Getenv: env(nil), UserFile: strings.NewReader("branchPrefix: dan/{source}-\n"), UserFileName: "config.yaml"})
	assert.Error(t, err, "a prefix in braces is checked as it is rewritten")
}
