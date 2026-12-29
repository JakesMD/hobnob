package e2e

import "testing"

func TestE2E_Modules_InternalModuleHiddenButCallable(t *testing.T) {
	// given a module imported with a "_" prefix, when its tasks are used,
	// then they're hidden from --list but still callable via call: from a
	// parent task (why: a helper module must stay out of the menu without
	// becoming unusable)
	// Arrange
	files := Files{
		"hobnob.yml": `
			modules:
			  - _farm: farm.yml
			tasks:
			  deploy:
			    steps:
			      - call: _farm:milk_cow
		`,
		"farm.yml": `
			tasks:
			  milk_cow:
			    steps:
			      - run: echo milked
		`,
	}

	// Act
	list := Run(t, Case{Files: files, Args: []string{"--list"}})
	run := Run(t, Case{Files: files, Args: []string{"deploy"}})

	// Assert
	list.OK(t)
	list.NotOut(t, "_farm:milk_cow")
	run.OK(t)
	run.Lines(t, "milked")
}

func TestE2E_Modules_TaskWithUnderscorePrefixStaysPrivateToItsOwnModule(t *testing.T) {
	// given a public module whose own task has a "_" prefix, when a parent
	// task tries to call it, then the call fails (why: a module's own
	// internal tasks aren't registered in the parent at all, unlike a
	// "_"-module's tasks, which are registered but hidden)
	// Arrange
	files := Files{
		"hobnob.yml": `
			modules:
			  - yard: yard.yml
			tasks:
			  parent:
			    steps:
			      - call: yard:_weed
		`,
		"yard.yml": `
			tasks:
			  clean:
			    steps:
			      - run: echo cleaned
			  _weed:
			    steps:
			      - run: echo weeded
		`,
	}

	// Act
	res := Run(t, Case{Files: files, Args: []string{"parent"}})
	clean := Run(t, Case{Files: files, Args: []string{"yard:clean"}})

	// Assert
	res.Fails(t)
	clean.OK(t)
	clean.Lines(t, "cleaned")
}

func TestE2E_Modules_ShowFilterWhitelists(t *testing.T) {
	// given a module imported with show: [clean, fix], when die (not in the
	// list) is called, then it fails as unregistered (why: show: decides
	// which tasks exist in the parent, not just which are listed)
	// Arrange
	files := Files{
		"hobnob.yml": `
			modules:
			  - yard: yard.yml
			    show: [clean, fix]
			tasks: {}
		`,
		"yard.yml": `
			tasks:
			  clean:
			    steps:
			      - run: echo cleaned
			  fix:
			    steps:
			      - run: echo fixed
			  die:
			    steps:
			      - run: echo died
		`,
	}

	// Act
	clean := Run(t, Case{Files: files, Args: []string{"yard:clean"}})
	die := Run(t, Case{Files: files, Args: []string{"yard:die"}})

	// Assert
	clean.OK(t)
	die.Fails(t)
	die.Err(t, `no task "yard:die"`)
}

func TestE2E_Modules_HideFilterBlacklists(t *testing.T) {
	// given a module imported with hide: [die], when die is called, then it
	// fails as unregistered, while everything else imports normally (why:
	// hide: removes a task outright rather than just keeping it off the menu)
	// Arrange
	files := Files{
		"hobnob.yml": `
			modules:
			  - yard: yard.yml
			    hide: [die]
			tasks: {}
		`,
		"yard.yml": `
			tasks:
			  clean:
			    steps:
			      - run: echo cleaned
			  die:
			    steps:
			      - run: echo died
		`,
	}

	// Act
	clean := Run(t, Case{Files: files, Args: []string{"yard:clean"}})
	die := Run(t, Case{Files: files, Args: []string{"yard:die"}})

	// Assert
	clean.OK(t)
	die.Fails(t)
}

// Mutation: make Task.Hidden not suppress from --list
func TestE2E_Modules_FlattenExposesBareNameAndHidesPrefixedFromList(t *testing.T) {
	// given a module imported with flatten: true, when --list runs, then the
	// bare name is shown instead of the prefixed one, yet the prefixed alias
	// still works when called directly (why: flattening is about the menu;
	// existing scripts that use the prefixed name must keep working)
	// Arrange
	files := Files{
		"hobnob.yml": `
			modules:
			  - yard: yard.yml
			    flatten: true
			tasks: {}
		`,
		"yard.yml": `
			tasks:
			  clean:
			    steps:
			      - run: echo cleaned
		`,
	}

	// Act
	list := Run(t, Case{Files: files, Args: []string{"--list"}})
	bareRun := Run(t, Case{Files: files, Args: []string{"clean"}})
	prefixedRun := Run(t, Case{Files: files, Args: []string{"yard:clean"}})

	// Assert
	list.OK(t)
	list.Out(t, "clean")
	list.NotOut(t, "yard:clean")
	bareRun.OK(t)
	bareRun.Lines(t, "cleaned")
	prefixedRun.OK(t)
	prefixedRun.Lines(t, "cleaned")
}

// Mutation: make module flatten override a native task
func TestE2E_Modules_FlattenNeverOverridesNativeTask(t *testing.T) {
	// given the parent already has a task named the same as a flattened
	// module task, when run, then the parent's own task wins and the prefixed
	// alias stays visible in --list (why: importing a module must never
	// silently replace a task the parent defines itself)
	// Arrange
	files := Files{
		"hobnob.yml": `
			modules:
			  - yard: yard.yml
			    flatten: true
			tasks:
			  clean:
			    steps:
			      - run: echo parent-clean
		`,
		"yard.yml": `
			tasks:
			  clean:
			    steps:
			      - run: echo module-clean
		`,
	}

	// Act
	bare := Run(t, Case{Files: files, Args: []string{"clean"}})
	list := Run(t, Case{Files: files, Args: []string{"--list"}})

	// Assert
	bare.OK(t)
	bare.Lines(t, "parent-clean")
	list.OK(t)
	list.Out(t, "yard:clean")
}

func TestE2E_Modules_TaskCannotCallParentOnlyTask(t *testing.T) {
	// given a module task that tries to call: a task that only exists in the
	// parent, when run, then it fails (why: a module's own Cfg is isolated
	// from the parent — this is what makes a module portable/reusable rather
	// than implicitly coupled to whatever imports it)
	// Arrange
	files := Files{
		"hobnob.yml": `
			modules:
			  - yard: yard.yml
			tasks:
			  parent_only:
			    steps:
			      - run: echo should-not-be-reachable
		`,
		"yard.yml": `
			tasks:
			  clean:
			    steps:
			      - call: parent_only
		`,
	}
	c := Case{Files: files, Args: []string{"yard:clean"}}

	// Act
	res := Run(t, c)

	// Assert
	res.Fails(t)
	res.NotOut(t, "should-not-be-reachable")
}

func TestE2E_Modules_TemplatePathUsesDefaultWhenVarUnset(t *testing.T) {
	// given a module path written as a template with | default, when the
	// referenced var isn't set, then the default path is used (why: a
	// swappable module needs a working fallback when nobody swaps it)
	// Arrange
	c := Case{
		Files: Files{
			"hobnob.yml": `
				modules:
				  - farm: '{{.FARM_FILE | default "farm.yml"}}'
				tasks: {}
			`,
			"farm.yml": `
				tasks:
				  milk_cow:
				    steps:
				      - run: echo milked
			`,
		},
		Args: []string{"farm:milk_cow"},
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "milked")
}

func TestE2E_Modules_NestedFormatPathKeyBehavesLikeShorthand(t *testing.T) {
	// given the expanded modules: mapping form (path:/show:/flatten: keys),
	// when run, then it behaves identically to the shorthand form (why: the
	// expanded form exists only to make room for the keys, not to change
	// their meaning)
	// Arrange
	files := Files{
		"hobnob.yml": `
			modules:
			  - yard:
			      path: yard.yml
			      show: [clean]
			      flatten: true
			tasks: {}
		`,
		"yard.yml": `
			tasks:
			  clean:
			    steps:
			      - run: echo cleaned
			  die:
			    steps:
			      - run: echo died
		`,
	}

	// Act
	res := Run(t, Case{Files: files, Args: []string{"clean"}})
	dieRes := Run(t, Case{Files: files, Args: []string{"yard:die"}})

	// Assert
	res.OK(t)
	res.Lines(t, "cleaned")
	dieRes.Fails(t)
}

func TestE2E_Modules_SubdirRelativePathResolvesAgainstTaskfileDir(t *testing.T) {
	// given a module path pointing into a subdirectory, when run, then it
	// resolves relative to the taskfile's own directory (why: the taskfile
	// must work no matter which directory hobnob is invoked from)
	// Arrange
	c := Case{
		Files: Files{
			"hobnob.yml": `
				modules:
				  - sub: subdir/mod.yml
				tasks: {}
			`,
			"subdir/mod.yml": `
				tasks:
				  hello:
				    steps:
				      - run: echo hello-from-subdir
			`,
		},
		Args: []string{"sub:hello"},
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "hello-from-subdir")
}

func TestE2E_Modules_NestedImportNamespacesCorrectly(t *testing.T) {
	// given A imports B, and B imports C, when run, then B's own task and C's
	// task (via B's namespace) are both callable from A, but C is not
	// directly reachable from A (why: an import exposes only what that module
	// itself imports, under its namespace)
	// Arrange
	files := Files{
		"hobnob.yml": `
			modules:
			  - b: b.yml
			tasks: {}
		`,
		"b.yml": `
			modules:
			  - c: c.yml
			tasks:
			  b_task:
			    steps:
			      - run: echo b_task
		`,
		"c.yml": `
			tasks:
			  c_task:
			    steps:
			      - run: echo c_task
		`,
	}

	// Act
	bTask := Run(t, Case{Files: files, Args: []string{"b:b_task"}})
	nestedCTask := Run(t, Case{Files: files, Args: []string{"b:c:c_task"}})
	directCTask := Run(t, Case{Files: files, Args: []string{"c:c_task"}})

	// Assert
	bTask.OK(t)
	bTask.Lines(t, "b_task")
	nestedCTask.OK(t)
	nestedCTask.Lines(t, "c_task")
	directCTask.Fails(t)
}

func TestE2E_Modules_DiamondImportBothNamespacesWork(t *testing.T) {
	// given A imports both B and C, and both B and C import D, when run,
	// then D's task is reachable under both B's and C's namespace with no
	// error (why: the same module imported twice via different paths must
	// not conflict)
	// Arrange
	files := Files{
		"hobnob.yml": `
			modules:
			  - b: b.yml
			  - c: c.yml
			tasks: {}
		`,
		"b.yml": `
			modules:
			  - d: d.yml
			tasks:
			  b_task:
			    steps:
			      - run: echo b_task
		`,
		"c.yml": `
			modules:
			  - d: d.yml
			tasks:
			  c_task:
			    steps:
			      - run: echo c_task
		`,
		"d.yml": `
			tasks:
			  d_task:
			    steps:
			      - run: echo d_task
		`,
	}

	// Act
	bViaD := Run(t, Case{Files: files, Args: []string{"b:d:d_task"}})
	cViaD := Run(t, Case{Files: files, Args: []string{"c:d:d_task"}})

	// Assert
	bViaD.OK(t)
	bViaD.Lines(t, "d_task")
	cViaD.OK(t)
	cViaD.Lines(t, "d_task")
}

func TestE2E_Modules_SharedDirectAndTransitiveImportBothWork(t *testing.T) {
	// given A imports B (which imports C) and also imports C directly, when
	// run, then C is reachable both via B's namespace and directly (why:
	// importing a module directly must not clash with reaching it
	// transitively)
	// Arrange
	files := Files{
		"hobnob.yml": `
			modules:
			  - b: b.yml
			  - c: c.yml
			tasks: {}
		`,
		"b.yml": `
			modules:
			  - c: c.yml
			tasks:
			  b_task:
			    steps:
			      - run: echo b_task
		`,
		"c.yml": `
			tasks:
			  c_task:
			    steps:
			      - run: echo c_task
		`,
	}

	// Act
	viaB := Run(t, Case{Files: files, Args: []string{"b:c:c_task"}})
	direct := Run(t, Case{Files: files, Args: []string{"c:c_task"}})

	// Assert
	viaB.OK(t)
	direct.OK(t)
}

func TestE2E_Modules_CircularImportErrors(t *testing.T) {
	// given A imports B and B imports A, when run, then it fails rather than
	// hanging (why: cycle detection must stop the recursive load)
	// Arrange
	c := Case{
		Files: Files{
			"hobnob.yml": `
				modules:
				  - b: b.yml
				tasks:
				  t:
				    steps:
				      - run: echo hi
			`,
			"b.yml": `
				modules:
				  - a: hobnob.yml
				tasks: {}
			`,
		},
		Args: []string{"t"},
	}

	// Act
	res := Run(t, c)

	// Assert
	res.Fails(t)
}

func TestE2E_Modules_OwnEnvFileStaysPrivateToModule(t *testing.T) {
	// given a module with its own env: block, when a parent task echoes that
	// var, then it's unset there — a module's env: never leaks to the parent
	// (why: ${VAR-UNSET} distinguishes "unset" from "empty", proving
	// this isn't just an empty string)
	// Arrange
	c := Case{
		Files: Files{
			"hobnob.yml": `
				modules:
				  - mod: mod.yml
				tasks:
				  t:
				    steps:
				      - run: echo "v=${MODULE_VAR-UNSET}"
			`,
			"mod.yml": `
				env:
				  - module.env
				tasks:
				  ping:
				    steps:
				      - run: echo ping
			`,
			"module.env": "MODULE_VAR=from_module\n",
		},
		Args: []string{"t"},
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "v=UNSET")
}

func TestE2E_Modules_OwnEnvFileVisibleToItsOwnTasks(t *testing.T) {
	// given a module with its own env: block, when one of the module's own
	// tasks echoes that var, then it sees the value (why: regression guard —
	// the module-local scope env: files are loaded into was previously only
	// ever used to evaluate the module's own load-time templates (path,
	// show:/hide:/flatten:) and never reached the runtime scope a module task
	// actually executes with, so this rendered empty despite
	// OwnEnvFileStaysPrivateToModule already covering the non-leakage half)
	// Arrange
	c := Case{
		Files: Files{
			"hobnob.yml": `
				modules:
				  - mod: mod.yml
				tasks:
				  t:
				    steps:
				      - call: mod:ping
			`,
			"mod.yml": `
				env:
				  - module.env
				tasks:
				  ping:
				    steps:
				      - run: echo "v=${MODULE_VAR-UNSET}"
			`,
			"module.env": "MODULE_VAR=from_module\n",
		},
		Args: []string{"t"},
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "v=from_module")
}

func TestE2E_Modules_OwnEnvFileDoesNotOverrideExplicitWithVar(t *testing.T) {
	// given a module's own env: default and a call: site passing the same var
	// explicitly via with:, when the module task runs, then the caller's
	// with: value wins (why: a module's env: block is a default for its
	// subtree, not an override — matching how a root file's own env: block is
	// itself just the lowest layer scope.Load applies)
	// Arrange
	c := Case{
		Files: Files{
			"hobnob.yml": `
				modules:
				  - mod: mod.yml
				tasks:
				  t:
				    steps:
				      - call: mod:ping
				        with:
				          - MODULE_VAR: from_caller
			`,
			"mod.yml": `
				env:
				  - module.env
				tasks:
				  ping:
				    steps:
				      - run: echo "v={{.MODULE_VAR}}"
			`,
			"module.env": "MODULE_VAR=from_module\n",
		},
		Args: []string{"t"},
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "v=from_caller")
}

func TestE2E_Modules_OwnConstAlwaysOverridesParentValue(t *testing.T) {
	// given a module's own const: entry and a parent const: entry of the
	// same name, when a module task runs, then the module's own value wins
	// in its own subtree (why: a module's const: is a hard fact about that
	// module, not a default — ordinary lexical shadowing, the nearest
	// declaration wins, unlike a module's env:/vars:, which only ever fills
	// a gap)
	// Arrange
	c := Case{
		Files: Files{
			"hobnob.yml": `
				const:
				  - LABEL: from-parent
				modules:
				  - mod: mod.yml
				tasks:
				  t:
				    steps:
				      - call: mod:show
			`,
			"mod.yml": `
				const:
				  - LABEL: from-module
				tasks:
				  show:
				    steps:
				      - run: echo label={{.LABEL}}
			`,
		},
		Args: []string{"t"},
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "label=from-module")
}

func TestE2E_Modules_OwnConstDoesNotLeakToParent(t *testing.T) {
	// given a module's own const: entry, when the PARENT's own task (not a
	// module task) echoes that name, then it's unset there (why: a module's
	// const: never leaks up, matching every other file-scoped rule)
	// Arrange
	c := Case{
		Files: Files{
			"hobnob.yml": `
				modules:
				  - mod: mod.yml
				tasks:
				  t:
				    steps:
				      - call: mod:show
				      - run: echo "v=${LABEL-UNSET}"
			`,
			"mod.yml": `
				const:
				  - LABEL: from-module
				tasks:
				  show:
				    steps:
				      - run: echo label={{.LABEL}}
			`,
		},
		Args: []string{"t"},
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "label=from-module", "v=UNSET")
}

func TestE2E_Modules_OwnConstOverridesEvenACLIArg(t *testing.T) {
	// given a module's own const: entry and a CLI arg of the same name,
	// when a module task runs, then the module's const: still wins (why:
	// const: outranks CLI args at the root, and a module's own const:
	// shadows its subtree just as completely — the nearest declaration
	// always wins, regardless of what's above it)
	// Arrange
	c := Case{
		Files: Files{
			"hobnob.yml": `
				modules:
				  - mod: mod.yml
				tasks:
				  t:
				    steps:
				      - call: mod:show
			`,
			"mod.yml": `
				const:
				  - LABEL: from-module
				tasks:
				  show:
				    steps:
				      - run: echo label={{.LABEL}}
			`,
		},
		Args: []string{"t", "LABEL=from-cli"},
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "label=from-module")
}

func TestE2E_Modules_OwnVarsOnlyFillsGapLikeEnvDoes(t *testing.T) {
	// given a module's own vars: entry and a CLI arg of the same name, when
	// a module task runs, then the CLI arg wins (why: unlike const:, a
	// module's vars: is a default for its subtree, not an override — the
	// module can't tell whether the inherited value came from something
	// higher-priority than a default, so it never risks clobbering it)
	// Arrange
	c := Case{
		Files: Files{
			"hobnob.yml": `
				modules:
				  - mod: mod.yml
				tasks:
				  t:
				    steps:
				      - call: mod:show
			`,
			"mod.yml": `
				vars:
				  - HOST: mod-default
				tasks:
				  show:
				    steps:
				      - run: echo host={{.HOST}}
			`,
		},
		Args: []string{"t", "HOST=from-cli"},
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "host=from-cli")
}

func TestE2E_Modules_OwnVarsUsedWhenNothingElseSetsIt(t *testing.T) {
	// given a module's own vars: entry and nothing else supplying that name,
	// when a module task runs, then the module's default is used (why: the
	// positive half of OwnVarsOnlyFillsGapLikeEnvDoes; a default nobody
	// overrides must still apply)
	// Arrange
	c := Case{
		Files: Files{
			"hobnob.yml": `
				modules:
				  - mod: mod.yml
				tasks:
				  t:
				    steps:
				      - call: mod:show
			`,
			"mod.yml": `
				vars:
				  - HOST: mod-default
				tasks:
				  show:
				    steps:
				      - run: echo host={{.HOST}}
			`,
		},
		Args: []string{"t"},
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "host=mod-default")
}

func TestE2E_Modules_OwnVarsReadsOwnEnvFile(t *testing.T) {
	// given a module's own env: file and its own vars: entry built from it,
	// when a module task runs, then vars: sees the env: file's value (why: a
	// module's own env:/vars: follow the same upward-read model as the root
	// chain, see docs/adr/0001)
	// Arrange
	c := Case{
		Files: Files{
			"hobnob.yml": `
				modules:
				  - mod: mod.yml
				tasks:
				  t:
				    steps:
				      - call: mod:show
			`,
			"mod.yml": `
				env:
				  - module.env
				vars:
				  - URL: "https://{{.API_HOST}}/v1"
				tasks:
				  show:
				    steps:
				      - run: echo {{.URL}}
			`,
			"module.env": "API_HOST=staging.example.com\n",
		},
		Args: []string{"t"},
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "https://staging.example.com/v1")
}

func TestE2E_Modules_OwnVarsReadsOwnConst(t *testing.T) {
	// given a module's own const: entry and its own vars: entry built from
	// it, when a module task runs, then vars: sees the const: value (why: a
	// module's layers read upward exactly like the root chain's, see
	// docs/adr/0001)
	// Arrange
	c := Case{
		Files: Files{
			"hobnob.yml": `
				modules:
				  - mod: mod.yml
				tasks:
				  t:
				    steps:
				      - call: mod:show
			`,
			"mod.yml": `
				const:
				  - REGION: eu
				vars:
				  - LABEL: "app-{{.REGION}}"
				tasks:
				  show:
				    steps:
				      - run: echo {{.LABEL}}
			`,
		},
		Args: []string{"t"},
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "app-eu")
}

// Mutation: call scope.checkLoadRules from Load for the root only, not resolve
func TestE2E_Modules_OwnEnvPathReferencingOwnVarsNameFailsAtLoad(t *testing.T) {
	// given a module's own env: path template referencing its own vars: name,
	// when the file loads, then it errors naming the rule (why: env: sits
	// above vars: and no layer reads a lower one; a module's own file follows
	// the root chain's rule)
	// Arrange
	c := Case{
		Files: Files{
			"hobnob.yml": `
				modules:
				  - mod: mod.yml
				tasks:
				  t:
				    steps:
				      - call: mod:show
			`,
			"mod.yml": `
				vars:
				  - STAGE: dev

				env:
				  - "{{.STAGE}}.env"

				tasks:
				  show:
				    steps:
				      - run: echo hi
			`,
		},
		Args: []string{"t"},
	}

	// Act
	res := Run(t, c)

	// Assert
	res.Fails(t)
	res.Err(t, `env: "{{.STAGE}}.env" references .STAGE, declared in vars:`)
}

// Mutation: call scope.checkLoadRules from Load for the root only, not resolve
func TestE2E_Modules_OwnConstReadingImporterConstFailsAtLoad(t *testing.T) {
	// given a module whose const: reads a const: of the file importing it,
	// when the file loads, then it errors naming the module (why: a const:
	// is a closed world over its own file, so a module constant can't
	// quietly depend on whoever imports it)
	// Arrange
	c := Case{
		Files: Files{
			"hobnob.yml": `
				const:
				  - REGION: eu
				modules:
				  - mod: mod.yml
				tasks:
				  t:
				    steps:
				      - call: mod:show
			`,
			"mod.yml": `
				const:
				  - HOST: "api-{{ .REGION }}"

				tasks:
				  show:
				    steps:
				      - run: echo hi
			`,
		},
		Args: []string{"t"},
	}

	// Act
	res := Run(t, c)

	// Assert
	res.Fails(t)
	res.Err(t, `module "mod": const: HOST references .REGION, which is not a file constant`)
}

// Mutation: call scope.checkLoadRules from Load for the root only, not resolve
func TestE2E_Modules_OwnVarsSelfReferenceFailsAtLoad(t *testing.T) {
	// given a module whose vars: entry reads its own name, when the file
	// loads, then it errors naming the module (why: the vars: rules hold
	// per file, for modules as for the root)
	// Arrange
	c := Case{
		Files: Files{
			"hobnob.yml": `
				modules:
				  - mod: mod.yml
				tasks:
				  t:
				    steps:
				      - call: mod:show
			`,
			"mod.yml": `
				vars:
				  - PORT: '{{ .PORT | default "80" }}'

				tasks:
				  show:
				    steps:
				      - run: echo hi
			`,
		},
		Args: []string{"t"},
	}

	// Act
	res := Run(t, c)

	// Assert
	res.Fails(t)
	res.Err(t, `module "mod": vars: PORT references itself`)
}

func TestE2E_Modules_OwnVarsBuildFromTheValueThatWins(t *testing.T) {
	// given a module whose env: file sets STAGE=dev and whose vars: builds
	// LABEL from STAGE, when run with a STAGE=prod CLI arg, then LABEL is
	// built from prod (why: a module's chain reads its importer's resolved
	// scope, so its env: file loses to the CLI arg before vars: reads it)
	// Arrange
	c := Case{
		Files: Files{
			"hobnob.yml": `
				modules:
				  - m: ./mod.yml
				tasks:
				  a:
				    steps:
				      - call: m:show
			`,
			"mod.yml": `
				env:
				  - .env
				vars:
				  - LABEL: "built-from-{{.STAGE}}"
				tasks:
				  show:
				    steps:
				      - run: echo "STAGE={{.STAGE}} LABEL={{.LABEL}}"
			`,
			".env": "STAGE=dev\n",
		},
		Args: []string{"a", "STAGE=prod"},
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "STAGE=prod LABEL=built-from-prod")
}

func TestE2E_Modules_NestedModuleTaskSeesParentModuleFileScope(t *testing.T) {
	// given a parent module whose env: file sets REGION and a sub-module
	// whose vars: builds from it, when the root calls the sub-module's task
	// directly, then both REGION and the built value reach it (why: a
	// module's file scope applies to its whole subtree, so the value the
	// sub-module read at load is the value its task sees at run time)
	// Arrange
	c := Case{
		Files: Files{
			"hobnob.yml": `
				modules:
				  - p: ./parent.yml
				tasks:
				  a:
				    steps:
				      - call: p:c:show
			`,
			"parent.yml": `
				env:
				  - parent.env
				modules:
				  - c: ./child.yml
				tasks: {}
			`,
			"parent.env": "REGION=eu\n",
			"child.yml": `
				env:
				  - child.env
				vars:
				  - HOST: "{{.REGION}}.example.com"
				tasks:
				  show:
				    steps:
				      - run: echo "REGION={{.REGION}} HOST={{.HOST}}"
			`,
			"child.env": "REGION=us\n",
		},
		Args: []string{"a"},
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "REGION=eu HOST=eu.example.com")
}

// Mutation: drop the ambient-flag clear in scope.Scope.Set
func TestE2E_Modules_SetStepOnOSEnvNameBeatsModuleVarsDefault(t *testing.T) {
	// given EDITOR only in the OS env and a module whose vars: defaults it,
	// when a root task's set: step overwrites EDITOR and then calls the
	// module's task, then the set: value reaches it (why: a timeline write
	// claims the name, so the module's vars: may only fill a gap, not
	// clobber what a step just wrote)
	// Arrange
	c := Case{
		Files: Files{
			"hobnob.yml": `
				modules:
				  - m: ./mod.yml
				tasks:
				  a:
				    steps:
				      - set:
				          - EDITOR: from-set-step
				      - call: m:show
			`,
			"mod.yml": `
				vars:
				  - EDITOR: from-module-vars
				tasks:
				  show:
				    steps:
				      - run: echo "EDITOR={{.EDITOR}}"
			`,
		},
		Env:  map[string]string{"EDITOR": "vim"},
		Args: []string{"a"},
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "EDITOR=from-set-step")
}

func TestE2E_Modules_CallWithOnOSEnvNameBeatsModuleVarsDefault(t *testing.T) {
	// given EDITOR only in the OS env and a module whose vars: defaults it,
	// when a root task calls the module's task passing EDITOR via with:,
	// then the with: value reaches it (why: with: is a timeline write too,
	// so it claims the name just as set: does)
	// Arrange
	c := Case{
		Files: Files{
			"hobnob.yml": `
				modules:
				  - m: ./mod.yml
				tasks:
				  a:
				    steps:
				      - call: m:show
				        with:
				          - EDITOR: from-with
			`,
			"mod.yml": `
				vars:
				  - EDITOR: from-module-vars
				tasks:
				  show:
				    steps:
				      - run: echo "EDITOR={{.EDITOR}}"
			`,
		},
		Env:  map[string]string{"EDITOR": "vim"},
		Args: []string{"a"},
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "EDITOR=from-with")
}

func TestE2E_Modules_CallIntoOnOSEnvNameBeatsModuleVarsDefault(t *testing.T) {
	// given EDITOR only in the OS env and a module whose vars: defaults it,
	// when a root task pulls EDITOR back from a call: via into: and then
	// calls the module's task, then the into: value reaches it (why: into:
	// is a timeline write too, so it claims the name just as set: does)
	// Arrange
	c := Case{
		Files: Files{
			"hobnob.yml": `
				modules:
				  - m: ./mod.yml
				tasks:
				  a:
				    steps:
				      - call: _pick
				        into:
				          - EDITOR: .PICKED
				      - call: m:show
				  _pick:
				    steps:
				      - set:
				          - PICKED: from-into
			`,
			"mod.yml": `
				vars:
				  - EDITOR: from-module-vars
				tasks:
				  show:
				    steps:
				      - run: echo "EDITOR={{.EDITOR}}"
			`,
		},
		Env:  map[string]string{"EDITOR": "vim"},
		Args: []string{"a"},
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "EDITOR=from-into")
}

func TestE2E_Modules_LoopVarOnOSEnvNameBeatsModuleVarsDefault(t *testing.T) {
	// given ITEM only in the OS env and a module whose vars: defaults it,
	// when a root task loops and calls the module's task from the loop body,
	// then each iteration's ITEM reaches it (why: a loop: binding is a
	// timeline write for the iteration, so it claims the name just as set:
	// does)
	// Arrange
	c := Case{
		Files: Files{
			"hobnob.yml": `
				modules:
				  - m: ./mod.yml
				tasks:
				  a:
				    steps:
				      - loop: [one, two]
				        steps:
				          - call: m:show
			`,
			"mod.yml": `
				vars:
				  - ITEM: from-module-vars
				tasks:
				  show:
				    steps:
				      - run: echo "ITEM={{.ITEM}}"
			`,
		},
		Env:  map[string]string{"ITEM": "from-env"},
		Args: []string{"a"},
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "ITEM=one", "ITEM=two")
}

func TestE2E_Modules_GetAnsweredByOSEnvBeatsModuleVarsDefault(t *testing.T) {
	// given EDITOR only in the OS env and a module whose vars: defaults it,
	// when a root task's get: accepts the OS env value as its answer and
	// then calls the module's task, then the accepted answer reaches it
	// (why: a get: answered from scope claims the name, so a later default
	// can't quietly swap out what the task already took as its answer)
	// Arrange
	c := Case{
		Files: Files{
			"hobnob.yml": `
				modules:
				  - m: ./mod.yml
				tasks:
				  a:
				    steps:
				      - get: [EDITOR]
				      - call: m:show
			`,
			"mod.yml": `
				vars:
				  - EDITOR: from-module-vars
				tasks:
				  show:
				    steps:
				      - run: echo "EDITOR={{.EDITOR}}"
			`,
		},
		Env:  map[string]string{"EDITOR": "vim"},
		Args: []string{"a"},
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "EDITOR=vim")
}

const globModuleFiles = `
	tasks:
	  get-a:
	    steps:
	      - run: echo got-a
	  get-user:
	    steps:
	      - run: echo got-user
	  get-wip:
	    steps:
	      - run: echo got-wip
	  put-a:
	    steps:
	      - run: echo put-a
	  _secret:
	    steps:
	      - run: echo secret
`

func globModule(options string) Files {
	return Files{
		"hobnob.yml": `
			modules:
			  - yard: yard.yml
			    ` + options + `
			tasks: {}
		`,
		"yard.yml": globModuleFiles,
	}
}

func TestE2E_Modules_HidePatternDropsMatchingTasks(t *testing.T) {
	// given a module imported with hide: ["get-*"], when a get- task and
	// another task are called, then the get- task fails as unregistered and
	// the other runs (why: a pattern removes a whole family outright)
	// Arrange
	files := globModule(`hide: ["get-*"]`)

	// Act
	hidden := Run(t, Case{Files: files, Args: []string{"yard:get-a"}})
	kept := Run(t, Case{Files: files, Args: []string{"yard:put-a"}})

	// Assert
	hidden.Fails(t)
	hidden.Err(t, `no task "yard:get-a"`)
	kept.OK(t)
}

func TestE2E_Modules_ShowPatternImportsOnlyMatchingTasks(t *testing.T) {
	// given a module imported with show: ["get-*"], when --list runs, then
	// only get- tasks appear (why: show: picks a family by pattern)
	// Arrange
	files := globModule(`show: ["get-*"]`)

	// Act
	list := Run(t, Case{Files: files, Args: []string{"--list"}})
	other := Run(t, Case{Files: files, Args: []string{"yard:put-a"}})

	// Assert
	list.OK(t)
	list.Out(t, "yard:get-a")
	list.NotOut(t, "yard:put-a")
	other.Fails(t)
}

func TestE2E_Modules_ShowBangPatternExcludesName(t *testing.T) {
	// given show: ["get-*", "!get-wip"], when get-wip and get-a are called,
	// then get-wip fails and get-a runs (why: ! carves an exception)
	// Arrange
	files := globModule(`show: ["get-*", "!get-wip"]`)

	// Act
	wip := Run(t, Case{Files: files, Args: []string{"yard:get-wip"}})
	got := Run(t, Case{Files: files, Args: []string{"yard:get-a"}})

	// Assert
	wip.Fails(t)
	got.OK(t)
}

func TestE2E_Modules_HideBangPatternSparesName(t *testing.T) {
	// given hide: ["get-*", "!get-user"], when get-user and get-a are called,
	// then get-user runs and get-a fails (why: ! spares a name from hiding)
	// Arrange
	files := globModule(`hide: ["get-*", "!get-user"]`)

	// Act
	spared := Run(t, Case{Files: files, Args: []string{"yard:get-user"}})
	hidden := Run(t, Case{Files: files, Args: []string{"yard:get-a"}})

	// Assert
	spared.OK(t)
	hidden.Fails(t)
}

// Mutation: drop the HasPlain guard on the hide: matcher in config.RegisterModuleTasks
func TestE2E_Modules_HideWithOnlyBangPatternHidesNothing(t *testing.T) {
	// given hide: ["!get-user"] alone, when get-a is called, then it runs
	// (why: an exception with nothing to except from drops nothing)
	// Arrange
	files := globModule(`hide: ["!get-user"]`)

	// Act
	res := Run(t, Case{Files: files, Args: []string{"yard:get-a"}})

	// Assert
	res.OK(t)
}

func TestE2E_Modules_ShowAndHidePatternsCombine(t *testing.T) {
	// given show: ["get-*"] and hide: ["*-wip"], when get-wip and get-a are
	// called, then get-wip fails and get-a runs (why: show: picks, then
	// hide: drops from those)
	// Arrange
	files := globModule(`show: ["get-*"]
			    hide: ["*-wip"]`)

	// Act
	wip := Run(t, Case{Files: files, Args: []string{"yard:get-wip"}})
	got := Run(t, Case{Files: files, Args: []string{"yard:get-a"}})

	// Assert
	wip.Fails(t)
	got.OK(t)
}

func TestE2E_Modules_PatternIsTemplatedFirst(t *testing.T) {
	// given hide: ["{{.PFX}}-*"] with PFX set to get, when a get- task is
	// called, then it fails as unregistered (why: entries render before
	// compiling, as match: patterns do)
	// Arrange
	files := Files{
		"hobnob.yml": `
			vars:
			  - PFX: get
			modules:
			  - yard: yard.yml
			    hide: ["{{.PFX}}-*"]
			tasks: {}
		`,
		"yard.yml": globModuleFiles,
	}

	// Act
	hidden := Run(t, Case{Files: files, Args: []string{"yard:get-a"}})
	kept := Run(t, Case{Files: files, Args: []string{"yard:put-a"}})

	// Assert
	hidden.Fails(t)
	kept.OK(t)
}

func TestE2E_Modules_MalformedPatternFailsLoadNamingModuleAndField(t *testing.T) {
	// given hide: ["get-[a"], when anything runs, then loading fails naming
	// the module and hide (why: a bad pattern must not import silently wrong)
	// Arrange
	files := globModule(`hide: ["get-[a"]`)

	// Act
	res := Run(t, Case{Files: files, Args: []string{"--list"}})

	// Assert
	res.Fails(t)
	res.Err(t, `module "yard" hide:`)
}

func TestE2E_Modules_PrivateTaskStaysUnimportedUnderShowStar(t *testing.T) {
	// given show: ["*"], when --list runs and _secret is called, then the
	// public tasks import and _secret does not (why: private stays private)
	// Arrange
	files := globModule(`show: ["*"]`)

	// Act
	list := Run(t, Case{Files: files, Args: []string{"--list"}})
	secret := Run(t, Case{Files: files, Args: []string{"yard:_secret"}})

	// Assert
	list.OK(t)
	list.Out(t, "yard:put-a")
	list.NotOut(t, "_secret")
	secret.Fails(t)
}

func TestE2E_Modules_ExactNamesStillFilter(t *testing.T) {
	// given show: [get-a], when get-a and get-user are called, then only
	// get-a runs (why: plain names keep working as patterns)
	// Arrange
	files := globModule(`show: [get-a]`)

	// Act
	got := Run(t, Case{Files: files, Args: []string{"yard:get-a"}})
	other := Run(t, Case{Files: files, Args: []string{"yard:get-user"}})

	// Assert
	got.OK(t)
	other.Fails(t)
}

func TestE2E_Modules_FlattenWorksOnPatternFilteredSet(t *testing.T) {
	// given show: ["get-*"] with flatten: true, when the bare get-a and
	// put-a are called, then get-a runs and put-a is unregistered (why:
	// patterns filter before flattening)
	// Arrange
	files := globModule(`show: ["get-*"]
			    flatten: true`)

	// Act
	bare := Run(t, Case{Files: files, Args: []string{"get-a"}})
	other := Run(t, Case{Files: files, Args: []string{"put-a"}})

	// Assert
	bare.OK(t)
	bare.Lines(t, "got-a")
	other.Fails(t)
}

func TestE2E_Modules_PatternMatchingIgnoresCase(t *testing.T) {
	// given hide: ["GET-*"], when get-a is called, then it fails as
	// unregistered (why: matching is case-insensitive, as match: is)
	// Arrange
	files := globModule(`hide: ["GET-*"]`)

	// Act
	res := Run(t, Case{Files: files, Args: []string{"yard:get-a"}})

	// Assert
	res.Fails(t)
	res.Err(t, `no task "yard:get-a"`)
}

func TestE2E_Modules_StarMatchesAcrossColonInNestedTaskName(t *testing.T) {
	// given a module that imports its own module, when the outer import
	// hides "inner:*", then the re-exported task is unregistered while the
	// module's own task runs (why: * must cross : in nested names)
	// Arrange
	files := Files{
		"hobnob.yml": `
			modules:
			  - outer: outer.yml
			    hide: ["inner:*"]
			tasks: {}
		`,
		"outer.yml": `
			modules:
			  - inner: inner.yml
			tasks:
			  own:
			    steps:
			      - run: echo own
		`,
		"inner.yml": `
			tasks:
			  deep:
			    steps:
			      - run: echo deep
		`,
	}

	// Act
	deep := Run(t, Case{Files: files, Args: []string{"outer:inner:deep"}})
	own := Run(t, Case{Files: files, Args: []string{"outer:own"}})

	// Assert
	deep.Fails(t)
	own.OK(t)
}

func TestE2E_Modules_ShowPatternMatchingNothingImportsNothing(t *testing.T) {
	// given show: ["nope-*"], when --list runs, then it succeeds and lists no
	// yard task (why: like naming a task the module lacks, it is no error)
	// Arrange
	files := globModule(`show: ["nope-*"]`)

	// Act
	list := Run(t, Case{Files: files, Args: []string{"--list"}})

	// Assert
	list.OK(t)
	list.NotOut(t, "yard:")
}
