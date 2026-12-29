package e2e

import "testing"

func TestE2E_RunInto_StdoutCapture(t *testing.T) {
	// given into: stdout, when a command prints to stdout, then the raw
	// output is captured into the named var (why: capturing a command's
	// output is into:'s core job)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: printf 'hello'
		        into:
		          - OUT: stdout
		      - run: echo captured={{.OUT}}
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, "hello", "captured=hello")
}

func TestE2E_RunInto_StderrCapture(t *testing.T) {
	// given into: stderr, when a command prints to stderr, then the raw
	// stderr is captured separately from stdout (why: tools often report what
	// matters on stderr)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: printf 'err msg' >&2
		        into:
		          - ERR: stderr
		      - run: echo captured={{.ERR}}
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, "captured=err msg")
}

func TestE2E_RunInto_FilterChain(t *testing.T) {
	// given into: sources piped through filters, when captured, then each
	// filter applies left to right (why: into: uses the same filter registry
	// as {{ }} templates, not a separate hand-rolled pipe grammar)
	// Arrange
	tests := []struct {
		name     string
		command  string
		filter   string
		rawLines []string // what the command itself prints, before capture
		wantEcho string   // what the captured+filtered var renders as
	}{
		{name: "trim", command: `printf 'hello\n'`, filter: "stdout | trim", rawLines: []string{"hello"}, wantEcho: "out=hello"},
		{name: "upper", command: `printf 'hello'`, filter: "stdout | upper", rawLines: []string{"hello"}, wantEcho: "out=HELLO"},
		{name: "lower", command: `printf 'HELLO'`, filter: "stdout | lower", rawLines: []string{"HELLO"}, wantEcho: "out=hello"},
		{name: "trim-then-upper-chains-left-to-right", command: `printf '  hello  \n'`, filter: "stdout | trim | upper", rawLines: []string{"  hello  "}, wantEcho: "out=HELLO"},
		{name: "accessor-on-the-into-source", command: `printf '{"name":"hobnob"}'`, filter: `stdout.name`, rawLines: []string{`{"name":"hobnob"}`}, wantEcho: "out=hobnob"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// Act
			res := Run(t, Case{
				Files: Files{"hobnob.yml": "tasks:\n  t:\n    steps:\n      - run: " + test.command + "\n        into:\n          - OUT: " + test.filter + "\n      - run: echo out={{.OUT}}\n"},
				Args:  []string{"t"},
			})

			// Assert
			res.OK(t)
			res.Lines(t, append(append([]string{}, test.rawLines...), test.wantEcho)...)
		})
	}
}

func TestE2E_RunInto_LinesProducesRealArray(t *testing.T) {
	// given into: stdout | lines on multi-line output, when the result is
	// looped over, then it behaves as a real array, not text that merely
	// looks like a JSON array (why: loop: only iterates a typed Array)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: printf 'alpha\nbeta\ngamma'
		        into:
		          - ITEMS: stdout | lines
		      - loop: .ITEMS
		        steps:
		          - run: echo item={{.ITEM}}
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, "alpha", "beta", "gamma", "item=alpha", "item=beta", "item=gamma")
}

func TestE2E_RunInto_TwoEntriesCaptureIndependently(t *testing.T) {
	// given two into: entries on one step, when the command writes to both
	// streams, then each is captured into its own var (why: the streams must
	// not cross-talk)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: printf 'out' && printf 'err' >&2
		        into:
		          - OUT: stdout
		          - ERR: stderr
		      - run: echo out={{.OUT}} err={{.ERR}}
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, "out", "out=out err=err")
}

func TestE2E_RunInto_UnknownFilterErrors(t *testing.T) {
	// given into: piped through a filter that doesn't exist, when executed,
	// then fails naming the bad filter (why: a typo'd filter must not
	// silently no-op)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: printf 'hello'
		        into:
		          - OUT: stdout | nope
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.Fails(t)
	res.Err(t, "into OUT")
}

func TestE2E_RunInto_UnknownSourceErrors(t *testing.T) {
	// given into: from a source that isn't stdout or stderr, when executed,
	// then fails naming the bad source (why: a typo'd source must not
	// silently capture nothing)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: printf 'hello'
		        into:
		          - OUT: stdin
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.Fails(t)
	res.Err(t, "into OUT")
	res.Err(t, "must be stdout, stderr or exit")
}

func TestE2E_RunInto_NestedObjectAssemblesTypedFields(t *testing.T) {
	// given a nested-object into: entry whose leaves access one JSON
	// response, when executed, then it assembles a single JSON var with
	// numbers kept as real numbers, not stringified (why: the tree is built
	// typed and marshaled once, not string-concatenated)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: printf '{"id":42,"profile":{"name":"Ada"}}'
		        into:
		          - CUSTOM:
		              id: stdout.id
		              name: stdout.profile.name
		      - run: echo id={{.CUSTOM.id}} name={{.CUSTOM.name}}
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, `{"id":42,"profile":{"name":"Ada"}}`, "id=42 name=Ada")
}

func TestE2E_RunInto_NestedObjectQuoteEscaped(t *testing.T) {
	// given a nested into: leaf whose accessed value contains a double
	// quote, when assembled, then the quote is escaped rather than
	// corrupting the resulting JSON (why: same injection-bug regression as
	// set:/with: — marshal happens once, after every leaf evaluates)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: |
		          printf '%s' '{"msg":"he said \"hi\""}'
		        into:
		          - OUT:
		              msg: stdout.msg
		      - run: |
		          echo '{{.OUT.msg}}'
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, `{"msg":"he said \"hi\""}`, `he said "hi"`)
}

func TestE2E_Run_ScopeVarOverridesInheritedEnv(t *testing.T) {
	// given an env var and a scope var of the same name, when a run: command
	// reads it, then the scope value wins (why: exec's first-occurrence
	// semantics means a naive append-only env build would silently lose the
	// override)
	// Arrange
	c := Case{
		Yml: `
			tasks:
			  t:
			    steps:
			      - set:
			          - FOO: from-scope
			      - run: printf '%s' "$FOO"
			        into:
			          - RESULT: stdout
			      - run: echo result={{.RESULT}}
		`,
		Args: []string{"t"},
		Env:  map[string]string{"FOO": "from-env"},
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "from-scope", "result=from-scope")
}

func TestE2E_Run_EnvVarNotInScopeStillVisible(t *testing.T) {
	// given an env var never referenced by scope, when a run: command reads
	// it, then it still passes through to the child process (why: commands
	// rely on the inherited environment, e.g. PATH and tokens)
	// Arrange
	c := Case{
		Yml: `
			tasks:
			  t:
			    steps:
			      - run: printf '%s' "$BAR"
			        into:
			          - RESULT: stdout
			      - run: echo result={{.RESULT}}
		`,
		Args: []string{"t"},
		Env:  map[string]string{"BAR": "from-env"},
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "from-env", "result=from-env")
}

// Mutation: print a skipped run: step as "skipped" instead of its command
func TestE2E_Run_IfFalseSkipsAndPrintsSkipLine(t *testing.T) {
	// given a run: step whose if: evaluates false, when executed, then the
	// command doesn't run and a skip line names it (why: a silently
	// skipped step looks like a bug)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: echo should-not-run
		        if: '[ "{{.ENABLED}}" = "true" ]'
	`

	// Act
	res := Yml(t, yml, "t", "ENABLED=false")

	// Assert
	res.OK(t)
	res.Out(t, "t ⊘ echo should-not-run\n")
	res.NotOut(t, "t $", "t │")
}

func TestE2E_Run_SoftSwallowsFailure(t *testing.T) {
	// given a soft: true run: step whose command exits non-zero, when
	// executed, then the error is swallowed and execution continues past it
	// (why: soft: marks a step whose failure is acceptable)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: exit 1
		        soft: true
		      - run: echo after
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, "after")
}

func TestE2E_RunInto_DynamicKeyReadsCallerScope(t *testing.T) {
	// given a run: into: accessor with a dynamic key, when executed, then the
	// key resolves against the caller's scope, even when nested inside one of
	// the caller's objects (why: the captured stream is the leaf's source,
	// not the whole scope the leaf's expressions see)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - set:
		          - KEY: name
		          - JIRA: { field: customfield_1 }
		      - run: printf '{"name":"Ada","customfield_1":"Fix login"}'
		        into:
		          - NAME: stdout[.KEY]
		          - TITLE: stdout[.JIRA.field]
		      - run: echo "{{.NAME}} / {{.TITLE}}"
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, `{"name":"Ada","customfield_1":"Fix login"}`, "Ada / Fix login")
}

func TestE2E_RunInto_UnspacedPipeAppliesFilter(t *testing.T) {
	// given a run: into: leaf with a filter chain written without spaces
	// around the pipe, when executed, then the filter applies exactly as it
	// does with spaces (why: same leaf grammar as call: into:)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: printf '  padded  '
		        into:
		          - OUT: stdout|trim
		      - run: echo "out=[{{.OUT}}]"
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, "  padded  ", "out=[padded]")
}

func TestE2E_RunInto_TemplateLeafReadsCallerScope(t *testing.T) {
	// given a run: into: entry written as a {{ }} template, when executed,
	// then it renders against the caller's scope, including an entry mapped
	// just above it (why: one into: grammar for run: and call:, where a
	// template leaf builds on earlier entries)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: printf 'app.log'
		        into:
		          - LOG: stdout
		          - ARCHIVE: "/var/{{.LOG}}.old"
		      - run: echo "{{.ARCHIVE}}"
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, "app.log", "/var/app.log.old")
}

func TestE2E_RunInto_DynamicKeyNamedSRCReadsCallerScope(t *testing.T) {
	// given a caller var named SRC used as a dynamic key in a run: into:
	// leaf, when executed, then the key is the caller's value (why: no user
	// var name may collide with how the leaf binds its source internally)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - set:
		          - SRC: a
		      - run: printf '{"a":"from-caller-key"}'
		        into:
		          - OUT: stdout[.SRC]
		      - run: echo "out={{.OUT}}"
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, `{"a":"from-caller-key"}`, "out=from-caller-key")
}

// Mutation: append a spread's list whole in literal's node.eval
// Mutation: make literal.intoLeaf never report a spread
func TestE2E_RunInto_ListLiteralSpreadsCapturedList(t *testing.T) {
	// given an into: list literal spreading captured JSON stdout beside a
	// plain leaf, when the step runs, then the stdout items splice in ahead
	// of the exit code (why: into: builds structure, so it takes spread like
	// every other literal)

	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: echo '["a","b"]'
		        into:
		          - ALL: [stdout..., exit]
		      - run: echo '{{ .ALL }}'
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Out(t, `["a","b",0]`)
}

// Mutation: make literal.intoLeaf never report a spread
// Mutation: let literal.singleLeaf return a spread's template instead of erroring
func TestE2E_RunInto_SpreadOutsideAListErrors(t *testing.T) {
	// given a spread (...) in into: anywhere but a list, when the file loads,
	// then it errors (why: a spread splices items into a list, so elsewhere
	// it has nothing to splice into)
	// Arrange
	tests := []struct {
		name    string
		yml     string
		wantErr string
	}{
		{"given a single-value into: entry written stdout..., when the file loads, then it errors (why: OUT: stdout... has no list to splice into)", `
			tasks:
			  t:
			    steps:
			      - run: echo '[1]'
			        into:
			          - OUT: stdout...
		`, `into entry "OUT": "stdout..." spreads a list`},
		{"given a bare spread entry in into:'s entry list, when the file loads, then it errors (why: a spread names no variable to set)", `
			tasks:
			  t:
			    steps:
			      - run: echo '[1]'
			        into:
			          - stdout...
		`, `into entry "stdout...": a spread is not a KEY: value pair`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			res := Yml(t, tc.yml, "t")

			// Assert
			res.Fails(t)
			res.Err(t, tc.wantErr)
		})
	}
}

func TestE2E_RunInto_JoinFilterTurnsCapturedListIntoSeparatedText(t *testing.T) {
	// given stdout that captures as a JSON array, when piped through
	// | join "," in into:, then the var holds one comma-separated string
	// (why: the inverse of | split, for building a query param from a list)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: printf '["history","science"]'
		        into:
		          - CATEGORIES: stdout | join ","
		      - run: [echo, 'categories={{ .CATEGORIES }}']
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, `["history","science"]`, "categories=history,science")
}

// Mutation: print an unrenderable skipped run: step as "skipped" in runner.skippedRunText
func TestE2E_Run_SkippedStepWhoseCommandCannotRenderPrintsItAsWritten(t *testing.T) {
	// given a run: step with a false if: whose command template can't render,
	// when executed, then its skip line shows the command as written (why: a
	// skipped step names what it skips)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: echo {{ upper .MISSING }}
		        if: 'false'
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Out(t, "t ⊘ echo {{ upper .MISSING }}\n")
}
