package e2e

import (
	"fmt"
	"path/filepath"
	"testing"
)

func TestE2E_Call_WithAndIntoRoundTrip(t *testing.T) {
	// given a call: step that passes a var in via with: and maps one back via
	// into:, when it completes, then the parent sees the child's result under
	// the parent's own var name (why: with: and into: are the only doors
	// between caller and callee)
	// Arrange
	yml := `
		tasks:
		  parent:
		    steps:
		      - set:
		          - INPUT: hello
		      - call: child
		        with:
		          - MSG: "{{.INPUT}}"
		        into:
		          - RESULT: OUTPUT
		      - run: echo result={{.RESULT}}
		  child:
		    steps:
		      - set:
		          - OUTPUT: "{{.MSG}}_processed"
	`

	// Act
	res := Yml(t, yml, "parent")

	// Assert
	res.OK(t)
	res.Lines(t, "result=hello_processed")
}

func TestE2E_Call_IntoFilterChainOnBareKey(t *testing.T) {
	// given a bare into: leaf with a filter chain ("KEY | filter"), when the
	// call completes, then the chain actually applies (why: regression; this
	// used to build an unbraced ".KEY | chain" template, which text/template
	// treats as literal text, so the raw source string leaked into the var)
	// Arrange
	yml := `
		tasks:
		  parent:
		    steps:
		      - call: child
		        into:
		          - RESULT: OUTPUT | upper
		      - run: echo result={{.RESULT}}
		  child:
		    steps:
		      - set:
		          - OUTPUT: hello
	`

	// Act
	res := Yml(t, yml, "parent")

	// Assert
	res.OK(t)
	res.Lines(t, "result=HELLO")
}

func TestE2E_Call_IntoAccessorOnBareKey(t *testing.T) {
	// given a bare into: leaf combining an accessor and a filter chain
	// ("KEY.field | filter"), when the call completes, then both apply (why:
	// into: on a call: must accept the same expressions as anywhere else)
	// Arrange
	yml := `
		tasks:
		  parent:
		    steps:
		      - call: child
		        into:
		          - RESULT: OUTPUT.name | upper
		      - run: echo result={{.RESULT}}
		  child:
		    steps:
		      - set:
		          - OUTPUT: { name: ada }
	`

	// Act
	res := Yml(t, yml, "parent")

	// Assert
	res.OK(t)
	res.Lines(t, "result=ADA")
}

func TestE2E_Call_LaterIntoEntryTemplatesOverEarlier(t *testing.T) {
	// given two into: entries in one call: step, when the second templates
	// over the first, then it sees the first entry's already-mapped value
	// (why: into: resolves top-to-bottom, same as set:)
	// Arrange
	yml := `
		tasks:
		  parent:
		    steps:
		      - call: child
		        into:
		          - LOG_PATH: LOG_FILE
		          - ARCHIVE_PATH: "{{.LOG_PATH}}/archive"
		      - run: echo path={{.LOG_PATH}} archive={{.ARCHIVE_PATH}}
		  child:
		    steps:
		      - set:
		          - LOG_FILE: /var/log/app.log
	`

	// Act
	res := Yml(t, yml, "parent")

	// Assert
	res.OK(t)
	res.Lines(t, "path=/var/log/app.log archive=/var/log/app.log/archive")
}

// Mutation: skip Scope.Copy() before execCall
func TestE2E_Call_ScopeIsolation(t *testing.T) {
	// given a called child task that sets its own local vars, when the call
	// returns, then only the vars explicitly pulled back via into: exist in
	// the parent — everything else the child set stays sandboxed (why:
	// Scope.Copy() before every call: means child mutations don't leak
	// unless the caller opted in)
	// Arrange
	yml := `
		tasks:
		  parent:
		    steps:
		      - call: child
		        into:
		          - RESULT: OUTPUT
		      - run: echo result={{.RESULT}} leaked={{.CHILD_ONLY | default "no"}} output={{.OUTPUT | default "no"}}
		  child:
		    steps:
		      - set:
		          - OUTPUT: processed
		          - CHILD_ONLY: should-not-leak
	`

	// Act
	res := Yml(t, yml, "parent")

	// Assert
	res.OK(t)
	res.Lines(t, "result=processed leaked=no output=no")
}

func TestE2E_Call_IntoDotPrefixIsOptional(t *testing.T) {
	// given into: written with a leading dot (".OUTPUT") vs without, when the
	// call completes, then both resolve to the same child var (why: authors
	// write both, and neither should silently fail)
	// Arrange
	yml := `
		tasks:
		  parent:
		    steps:
		      - call: child
		        into:
		          - RESULT: .OUTPUT
		      - run: echo result={{.RESULT}}
		  child:
		    steps:
		      - set:
		          - OUTPUT: ok
	`

	// Act
	res := Yml(t, yml, "parent")

	// Assert
	res.OK(t)
	res.Lines(t, "result=ok")
}

func TestE2E_Call_IntoNestedObjectMixesBareAndTemplateLeaves(t *testing.T) {
	// given a nested into: object with one bare .FIELD leaf and one {{ }}
	// template leaf, when the call completes, then both resolve into a
	// single assembled JSON var (why: into:'s nested form reuses the same
	// dual-mode leaf grammar as the flat form, not a third one)
	// Arrange
	yml := `
		tasks:
		  parent:
		    steps:
		      - set:
		          - PREFIX: log
		      - call: child
		        into:
		          - CUSTOM:
		              output: .OUTPUT
		              label: "{{.PREFIX}}-entry"
		      - run: echo output={{.CUSTOM.output}} label={{.CUSTOM.label}}
		  child:
		    steps:
		      - set:
		          - OUTPUT: ok
	`

	// Act
	res := Yml(t, yml, "parent")

	// Assert
	res.OK(t)
	res.Lines(t, "output=ok label=log-entry")
}

func TestE2E_Call_WithMapLiteralQuoteEscaped(t *testing.T) {
	// given a with: map literal whose template leaf value contains a double
	// quote, when the child reads it back via an accessor, then the quote is
	// escaped rather than corrupting the JSON (why: with: shares parseSetNode
	// with set:, so it inherited — and must stay fixed for — the same
	// marshal-after-eval discipline)
	// Arrange
	yml := `
		tasks:
		  parent:
		    steps:
		      - set:
		          - NAME: 'he said "hi"'
		      - call: child
		        with:
		          - CUSTOM:
		              name: "{{.NAME}}"
		        into:
		          - RESULT: .RESOLVED
		      - run: |
		          echo '{{.RESULT}}'
		  child:
		    steps:
		      - set:
		          - RESOLVED: .CUSTOM.name
	`

	// Act
	res := Yml(t, yml, "parent")

	// Assert
	res.OK(t)
	res.Lines(t, `he said "hi"`)
}

func TestE2E_Call_SecretPassedThroughWithStaysMaskedUnderNewName(t *testing.T) {
	// given a secret passed into a child via with: under a different name,
	// when the child's run: command references the new name, then it's
	// still masked (why: masking matches on value, not var name — with:
	// takes no secret: flag of its own precisely because Scope.Copy() already
	// carries the parent's secret-ness across)
	// Arrange
	yml := `
		tasks:
		  parent:
		    steps:
		      - set:
		          - VAULT_TOKEN:
		              value: s3cr3t-value
		              secret: true
		      - call: child
		        with:
		          - TOKEN: "{{.VAULT_TOKEN}}"
		  child:
		    steps:
		      - run: ": {{.TOKEN}}"
	`

	// Act
	res := Yml(t, yml, "parent")

	// Assert
	res.OK(t)
	res.Masked(t, "s3cr3t-value")
}

func TestE2E_Call_ComposedSecretThroughWithMasksOnlySecretComponent(t *testing.T) {
	// given a with: value composing a secret and a non-secret var, when the
	// child displays the run: command, then only the secret component is
	// masked (why: the rest of the line must stay readable)
	// Arrange
	yml := `
		tasks:
		  parent:
		    steps:
		      - set:
		          - USER: admin
		          - PASS:
		              value: hunter2
		              secret: true
		      - call: child
		        with:
		          - DSN: "postgres://{{.USER}}:{{.PASS}}@db"
		  child:
		    steps:
		      - run: "true # {{.DSN}}"
	`

	// Act
	res := Yml(t, yml, "parent")

	// Assert
	res.OK(t)
	res.Out(t, "postgres://admin:****@db")
	res.NotOut(t, "hunter2")
}

func TestE2E_Call_ChildOnlySecretIntoLiteralLeafStaysMasked(t *testing.T) {
	// given a secret that exists only in the child, when the caller's into:
	// assembles it as a leaf of a map literal and a later run: references
	// that leaf, then it's masked (why: the caller never had the child's name
	// for the secret, so its value must travel across with it)
	// Arrange
	yml := `
		tasks:
		  parent:
		    steps:
		      - call: _login
		        into:
		          - CARD:
		              token: .TOKEN
		      - run: ": {{.CARD.token}}"
		  _login:
		    steps:
		      - set:
		          - TOKEN:
		              value: hunter2
		              secret: true
	`

	// Act
	res := Yml(t, yml, "parent")

	// Assert
	res.OK(t)
	res.Masked(t, "hunter2")
}

func TestE2E_Call_ChildOnlySecretIntoAccessorLeafStaysMasked(t *testing.T) {
	// given a child object that embeds a secret the caller never had, when
	// the caller's into: reaches into it with an accessor and a later run:
	// references the result, then it's masked (why: the object itself isn't
	// secret, but the value pulled out of it is one)
	// Arrange
	yml := `
		tasks:
		  parent:
		    steps:
		      - call: _login
		        into:
		          - T: .CREDS.token
		      - run: ": {{.T}}"
		  _login:
		    steps:
		      - set:
		          - TOKEN:
		              value: hunter2
		              secret: true
		          - CREDS:
		              token: "{{.TOKEN}}"
	`

	// Act
	res := Yml(t, yml, "parent")

	// Assert
	res.OK(t)
	res.Masked(t, "hunter2")
}

func TestE2E_Call_ChildOnlySecretStaysMaskedInALaterCall(t *testing.T) {
	// given a child-only secret the caller pulled in through an into:
	// literal, when the caller then calls another task that displays it,
	// then it's masked there too (why: a carried secret must survive the
	// next call:'s scope copy, like a named one does)
	// Arrange
	yml := `
		tasks:
		  parent:
		    steps:
		      - call: _login
		        into:
		          - CARD:
		              token: .TOKEN
		      - call: _show
		  _login:
		    steps:
		      - set:
		          - TOKEN:
		              value: hunter2
		              secret: true
		  _show:
		    steps:
		      - run: ": {{.CARD.token}}"
	`

	// Act
	res := Yml(t, yml, "parent")

	// Assert
	res.OK(t)
	res.Masked(t, "hunter2")
}

func TestE2E_Call_SecretInWithRejectedAtParseTime(t *testing.T) {
	// given a with: entry marked secret: true, when parsed, then it's
	// rejected rather than silently ignored (why: with: doesn't need its own
	// secret: flag — see the masking tests above — so allowing one would
	// just be a confusing dead knob)
	// Arrange
	yml := `
		tasks:
		  parent:
		    steps:
		      - call: child
		        with:
		          - TOKEN:
		              value: abc
		              secret: true
		  child:
		    steps:
		      - run: echo hi
	`

	// Act
	res := Yml(t, yml, "parent")

	// Assert
	res.Fails(t)
	res.Err(t, "secret")
}

func TestE2E_Call_DirTemplateUsesWithVar(t *testing.T) {
	// given a call: step's dir: template references a with: variable, when
	// the call runs, then dir: resolves using that with: value (why: the
	// child's scope — including with: vars — is populated before dir: is
	// evaluated)
	// Arrange
	c := Case{
		Files: Files{
			"hobnob.yml": `
				tasks:
				  parent:
				    steps:
				      - call: child
				        dir: "{{.TARGET_DIR}}"
				        with:
				          - TARGET_DIR: target
				  child:
				    steps:
				      - run: pwd
				        into:
				          - _PWD: stdout | trim
				      - run: echo pwd={{._PWD}}
			`,
			"target/.keep": "",
		},
		Args: []string{"parent"},
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	want := filepath.Join(res.Dir, "target")
	res.Lines(t, want, "pwd="+want)
}

func TestE2E_Call_SoftSwallowsOrdinaryChildFailure(t *testing.T) {
	// given a soft: true call: step whose child fails with an ordinary
	// command error, when executed, then the error is swallowed and execution
	// continues past it (why: soft: means the same on call: as on run:)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - call: child
		        soft: true
		      - run: echo after
		  child:
		    steps:
		      - run: exit 1
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, "after")
}

func TestE2E_Call_DirIfModuleMatrix(t *testing.T) {
	// given every combination of call-site dir:, the target task's own if:,
	// and whether the target lives in a module, when the call runs, then the
	// target's if: always gates it and a module task always sees its own
	// const: (why: a call-site dir: is just one input to the one task
	// invocation path, not a shortcut around the task's own rules)
	for _, callDir := range []bool{false, true} {
		for _, gateOpen := range []bool{false, true} {
			for _, inModule := range []bool{false, true} {
				name := fmt.Sprintf("callDir=%v/if=%v/module=%v", callDir, gateOpen, inModule)
				t.Run(name, func(t *testing.T) {
					// Arrange
					cond := "false"
					if gateOpen {
						cond = "true"
					}
					target := matrixTargetYml(cond, inModule)
					callStep := "- call: target"
					if inModule {
						callStep = "- call: m:target"
					}
					if callDir {
						callStep += "\n        dir: call-dir"
					}
					root := "modules:\n  - m: mod.yml\ntasks:\n  parent:\n    steps:\n      " + callStep + "\n"
					if !inModule {
						root += target
					}
					files := Files{
						"hobnob.yml":     root,
						"call-dir/.keep": "",
						"task-dir/.keep": "",
					}
					if inModule {
						files["mod.yml"] = "const:\n  - GREETING: from-module-const\ntasks:\n" + target
					} else {
						files["mod.yml"] = "tasks: {}\n"
					}

					// Act
					res := Run(t, Case{Files: files, Args: []string{"parent"}})

					// Assert
					res.OK(t)
					if !gateOpen {
						res.Lines(t)
						res.Out(t, "skipped")
						return
					}
					wantDir := filepath.Join(res.Dir, "task-dir")
					if callDir {
						wantDir = filepath.Join(res.Dir, "call-dir")
					}
					want := "pwd=" + wantDir
					if inModule {
						want += " greeting=from-module-const"
					}
					res.Lines(t, wantDir, want)
				})
			}
		}
	}
}

// matrixTargetYml renders the matrix's target task at tasks: indentation: a
// task-level dir: and if: gate, and a body that reports its cwd (plus the
// module const:, when it's a module task).
func matrixTargetYml(cond string, inModule bool) string {
	echo := "echo pwd={{._PWD}}"
	if inModule {
		echo += " greeting={{.GREETING}}"
	}
	return "  target:\n" +
		"    dir: task-dir\n" +
		"    if: \"" + cond + "\"\n" +
		"    steps:\n" +
		"      - run: pwd\n" +
		"        into:\n" +
		"          - _PWD: stdout | trim\n" +
		"      - run: " + echo + "\n"
}

func TestE2E_Call_IntoUnspacedPipeAppliesFilter(t *testing.T) {
	// given a call: into: leaf with a filter chain written without spaces
	// around the pipe, when the call completes, then the filter applies
	// exactly as it does with spaces (why: into: has one leaf grammar, parsed
	// as a template pipeline rather than split on a literal " | ")
	// Arrange
	yml := `
		tasks:
		  parent:
		    steps:
		      - call: child
		        into:
		          - OUT: NAME|trim
		      - run: echo "out=[{{.OUT}}]"
		  child:
		    steps:
		      - set:
		          - NAME: "  padded  "
	`

	// Act
	res := Yml(t, yml, "parent")

	// Assert
	res.OK(t)
	res.Lines(t, "out=[padded]")
}

// Mutation: return an empty value for an unset name in config.CallSource
func TestE2E_Call_IntoMissingKeyErrors(t *testing.T) {
	// given a call: into: leaf naming a var the child never set, when the
	// call completes, then the run fails with "not found" rather than
	// mapping an empty value (why: a typo in into: must not pass silently,
	// the same strictness every accessor has)
	// Arrange
	yml := `
		tasks:
		  parent:
		    steps:
		      - call: child
		        into:
		          - OUT: NAEM
		      - run: echo "out=[{{.OUT}}]"
		  child:
		    steps:
		      - set:
		          - NAME: bob
	`

	// Act
	res := Yml(t, yml, "parent")

	// Assert
	res.Fails(t)
	res.Err(t, `"NAEM" not found`)
}

func TestE2E_Call_IntoMissingKeyWithAccessorErrorsNotFound(t *testing.T) {
	// given a call: into: leaf whose missing head is followed by an
	// accessor, when the call completes, then the error says "not found",
	// not a wrong-kind "cannot index" (why: absence and wrong kind are
	// different errors, and only absence is the data's fault)
	// Arrange
	yml := `
		tasks:
		  parent:
		    steps:
		      - call: child
		        into:
		          - OUT: NAEM.x
		  child:
		    steps:
		      - set:
		          - NAME: bob
	`

	// Act
	res := Yml(t, yml, "parent")

	// Assert
	res.Fails(t)
	res.Err(t, `"NAEM" not found`)
}

func TestE2E_Call_IntoMissingKeyCaughtByDefault(t *testing.T) {
	// given a call: into: leaf naming a var the child may not set, piped
	// through default, when the child didn't set it, then the default is
	// mapped (why: default is the one escape hatch for absence)
	// Arrange
	yml := `
		tasks:
		  parent:
		    steps:
		      - call: child
		        into:
		          - OUT: MAYBE.x | default "none"
		      - run: echo "out={{.OUT}}"
		  child:
		    steps:
		      - set:
		          - NAME: bob
	`

	// Act
	res := Yml(t, yml, "parent")

	// Assert
	res.OK(t)
	res.Lines(t, "out=none")
}

func TestE2E_Call_IntoDynamicKeyReadsCallerScope(t *testing.T) {
	// given a call: into: accessor with a dynamic key, when the child has a
	// var of the same name, then the key still resolves against the
	// caller's scope (why: the child scope is only the leaf's source, same
	// as the captured streams are for run: into:)
	// Arrange
	yml := `
		tasks:
		  parent:
		    steps:
		      - set:
		          - KEY: b
		      - call: child
		        into:
		          - OUT: RESULT[.KEY]
		      - run: echo "out={{.OUT}}"
		  child:
		    steps:
		      - set:
		          - KEY: a
		          - RESULT: { a: from-child-key, b: from-caller-key }
	`

	// Act
	res := Yml(t, yml, "parent")

	// Assert
	res.OK(t)
	res.Lines(t, "out=from-caller-key")
}

// Mutation: drop the secret flag from runner.captureInto's Set
func TestE2E_Call_ChildSecretPulledByAccessorIsMasked(t *testing.T) {
	// given a once: task that pulls a child-only secret through an accessor
	// leaf, when the parent's command uses it, then the command line
	// masks that var (why: the var is flagged secret because its value holds
	// one, whatever the leaf's shape, not only for a bare key)
	// Arrange
	yml := `
		tasks:
		  parent:
		    steps:
		      - call: _session
		        into:
		          - T
		      - run: test -n "{{.T}}"
		  _session:
		    once: true
		    steps:
		      - call: _login
		        into:
		          - T: .CREDS.token
		  _login:
		    steps:
		      - set:
		          - TOKEN:
		              value: hunter2
		              secret: true
		          - CREDS:
		              token: "{{.TOKEN}}"
	`

	// Act
	res := Yml(t, yml, "parent")

	// Assert
	res.OK(t)
	res.Masked(t, "hunter2")
}

func TestE2E_Call_IntoBareNamePullsSameName(t *testing.T) {
	// given a call: whose into: lists a bare name, when the call completes,
	// then the parent gets the child's var under the same name (why: a bare
	// name is shorthand for NAME: .NAME, the common case of pulling a
	// prompt task's answer back unchanged)
	// Arrange
	yml := `
		tasks:
		  parent:
		    steps:
		      - call: _pick
		        into: [DISK]
		      - run: echo disk={{.DISK}}
		  _pick:
		    steps:
		      - set:
		          - DISK: /dev/disk4
	`

	// Act
	res := Yml(t, yml, "parent")

	// Assert
	res.OK(t)
	res.Lines(t, "disk=/dev/disk4")
}

func TestE2E_Call_IntoBareNameMixesWithMapEntries(t *testing.T) {
	// given an into: mixing a bare name with a NAME: expr entry, when the
	// call completes, then both apply, top to bottom (why: a bare name is
	// only shorthand, so it must sit anywhere a full entry can)
	// Arrange
	yml := `
		tasks:
		  parent:
		    steps:
		      - call: child
		        into:
		          - DISK
		          - DEV: "{{.DISK}}s1"
		          - SIZE: INFO.size
		      - run: echo disk={{.DISK}} dev={{.DEV}} size={{.SIZE}}
		  child:
		    steps:
		      - set:
		          - DISK: /dev/disk4
		          - INFO: { size: 32G }
	`

	// Act
	res := Yml(t, yml, "parent")

	// Assert
	res.OK(t)
	res.Lines(t, "disk=/dev/disk4 dev=/dev/disk4s1 size=32G")
}

func TestE2E_Call_IntoBareNameMissingErrors(t *testing.T) {
	// given a bare into: name the child never set, when the call completes,
	// then the run fails with "not found" (why: same strictness as NAME: .NAME)
	// Arrange
	yml := `
		tasks:
		  parent:
		    steps:
		      - call: child
		        into: [DSIK]
		  child:
		    steps:
		      - set:
		          - DISK: /dev/disk4
	`

	// Act
	res := Yml(t, yml, "parent")

	// Assert
	res.Fails(t)
	res.Err(t, `"DSIK" not found`)
}

// Mutation: drop the run: bare-entry check in parseStepNode
func TestE2E_Call_IntoBareNameOnRunRejectedAtParseTime(t *testing.T) {
	// given a bare name in a run: step's into:, when parsed, then it's
	// rejected (why: a run: step has no variables to pull by name, only
	// stdout, stderr and exit, so a bare name there is always a mistake)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: echo hi
		        into: [OUT]
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.Fails(t)
	res.Err(t, "into:", "OUT", "call:")
}

// Mutation: drop the "_" guard in config.CallSource
func TestE2E_Call_IntoCannotReadPrivateChildVar(t *testing.T) {
	// given a child that sets a _-prefixed var, when the caller's into:
	// names it, then the run fails naming it private, and | default does not
	// catch it (why: _ marks a task's scratch vars, which a caller must not
	// depend on)
	// Arrange
	yml := `
		tasks:
		  parent:
		    steps:
		      - call: child
		        into:
		          - RAW: ._RAW | default "x"
		  child:
		    steps:
		      - set:
		          - _RAW: secret-sauce
	`

	// Act
	res := Yml(t, yml, "parent")

	// Assert
	res.Fails(t)
	res.Err(t, "_RAW", "private")
}

func TestE2E_Call_IntoBareNameCannotReadPrivateChildVar(t *testing.T) {
	// given a bare _-prefixed name in into:, when the call completes, then
	// the run fails naming it private (why: the shorthand must not be a way
	// around the privacy rule)
	// Arrange
	yml := `
		tasks:
		  parent:
		    steps:
		      - call: child
		        into: [_RAW]
		  child:
		    steps:
		      - set:
		          - _RAW: secret-sauce
	`

	// Act
	res := Yml(t, yml, "parent")

	// Assert
	res.Fails(t)
	res.Err(t, "_RAW", "private")
}

func TestE2E_Call_PrivateVarsStillFlowDown(t *testing.T) {
	// given a caller holding a _-prefixed var, when it calls a child with
	// and without with:, and an into: template reads the caller's own _ var,
	// then all of it works (why: privacy is upward only — inheritance,
	// with: and the caller's own scope are unaffected)
	// Arrange
	yml := `
		tasks:
		  parent:
		    steps:
		      - set:
		          - _BASE: /mnt
		      - call: child
		        with:
		          - _SUB: usb
		        into:
		          - MOUNT
		          - LABEL: "{{._BASE}}-label"
		      - run: echo mount={{.MOUNT}} label={{.LABEL}}
		  child:
		    steps:
		      - set:
		          - MOUNT: "{{._BASE}}/{{._SUB}}"
	`

	// Act
	res := Yml(t, yml, "parent")

	// Assert
	res.OK(t)
	res.Lines(t, "mount=/mnt/usb label=/mnt-label")
}

// Mutation: append a spread's list whole in literal's node.eval
func TestE2E_Call_WithListLiteralSpreadsAList(t *testing.T) {
	// given a with: list literal spreading a caller list, when the call runs,
	// then the child sees one flat list (why: with: builds structure, so it
	// takes spread like every other literal)

	// Arrange
	yml := `
		tasks:
		  child:
		    steps:
		      - loop: .OPTS
		        steps:
		          - run: echo opt={{.ITEM}}
		  t:
		    steps:
		      - set:
		          - BASE: [-s, -L]
		      - call: child
		        with:
		          - OPTS: [.BASE..., --verbose]
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, "opt=-s", "opt=-L", "opt=--verbose")
}
