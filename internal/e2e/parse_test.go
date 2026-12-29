package e2e

import "testing"

func TestE2E_Parse_EmptyFileIsValidWithZeroTasks(t *testing.T) {
	// given a completely empty taskfile, when run with no args, then it's
	// treated as valid with zero tasks rather than a parse error (why: a
	// freshly created hobnob.yml must not be an error)
	// Arrange
	yml := ``

	// Act
	res := Yml(t, yml, "--list")

	// Assert
	res.OK(t)
	res.Out(t, "No tasks found")
}

func TestE2E_Parse_CommentOnlyFileIsValid(t *testing.T) {
	// given a taskfile containing only comments, when parsed, then it's valid
	// with zero tasks (why: a commented-out file is as empty as a blank one)
	// Arrange
	yml := `
		# just a comment, no actual content
	`

	// Act
	res := Yml(t, yml, "--list")

	// Assert
	res.OK(t)
	res.Out(t, "No tasks found")
}

func TestE2E_Parse_NullDocumentIsValid(t *testing.T) {
	// given a taskfile whose only content is a literal null, when parsed,
	// then it's valid with zero tasks (why: YAML's `null`/`~` is a
	// legitimate empty document, not malformed input)
	// Arrange
	yml := "null\n"

	// Act
	res := Yml(t, yml, "--list")

	// Assert
	res.OK(t)
	res.Out(t, "No tasks found")
}

func TestE2E_Parse_BareTopLevelKeysAreValid(t *testing.T) {
	// given env:/modules:/tasks: present but each with no children, when
	// parsed, then it's valid and yields nothing (why: a bare key is a
	// legitimate way to say "none of these yet", not malformed structure)
	// Arrange
	yml := `
		env:
		modules:
		tasks:
	`

	// Act
	res := Yml(t, yml, "--list")

	// Assert
	res.OK(t)
	res.Out(t, "No tasks found")
}

func TestE2E_Parse_MissingTaskfileErrors(t *testing.T) {
	// given --file pointing at a taskfile that doesn't exist, when run, then
	// it fails rather than silently falling back to discovery (why: an
	// explicit path that's wrong must never run some other file)
	// Arrange
	c := Case{Yml: "tasks: {}", Args: []string{"--file", "does-not-exist.yml", "t"}, Discover: true}

	// Act
	res := Run(t, c)

	// Assert
	res.Fails(t)
}

func TestE2E_Parse_UnknownTaskNameErrors(t *testing.T) {
	// given a task name that isn't declared anywhere in the file, when run,
	// then it fails (why: a typo'd task name must not silently do nothing)
	// Arrange
	yml := `
		tasks:
		  build:
		    steps:
		      - run: echo building
	`

	// Act
	res := Yml(t, yml, "deploy")

	// Assert
	res.Fails(t)
}

func TestE2E_Parse_EnvBlockMalformedMultiKeyEntryErrors(t *testing.T) {
	// given an env: entry that's mis-indented into holding two path keys
	// instead of one, when parsed, then it's a hard error (why: a silently
	// dropped or partly loaded env file is worse than a failure)
	// Arrange
	yml := `
		env:
		  - first.env:
		    second.env:
		tasks:
		  t:
		    steps:
		      - run: echo hi
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.Fails(t)
}

func TestE2E_Parse_ListSortsTasksAlphabeticallyRegardlessOfDeclarationOrder(t *testing.T) {
	// given tasks declared out of alphabetical order, when --list runs, then
	// they're shown sorted (why: sortedTaskNames sorts for display —
	// declaration order is preserved internally in cfg.TaskNames, but that's
	// not what the user sees in the menu)
	// Arrange
	yml := `
		tasks:
		  zebra:
		    steps:
		      - run: echo z
		  apple:
		    steps:
		      - run: echo a
	`

	// Act
	res := Yml(t, yml, "--list")

	// Assert
	res.OK(t)
	res.Order(t, "apple", "zebra")
}

func TestE2E_Parse_TemplateSyntaxInIntoKeyRejected(t *testing.T) {
	// given an into: entry whose parent key contains template syntax, when
	// parsed, then it's rejected (why: same rule as set:, applied at the
	// into: site too; var names must be static)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: echo hi
		        into:
		          - "{{.BAD}}": stdout
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.Fails(t)
	res.Err(t, "must not contain template syntax")
}

func TestE2E_Parse_TemplateSyntaxInBareGetNameRejected(t *testing.T) {
	// given get: [ "{{.BAD}}" ] (bare shorthand form), when parsed, then it's
	// rejected (why: var names must be static, at the bare get: site too)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get: ["{{.BAD}}"]
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.Fails(t)
	res.Err(t, "must not contain template syntax")
}

func TestE2E_Parse_TemplateSyntaxInFullGetNameRejected(t *testing.T) {
	// given a full-syntax get: entry whose var name contains template syntax,
	// when parsed, then it's rejected (why: var names must be static, at the
	// mapping get: site too)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - "{{.BAD}}":
		              info: nope
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.Fails(t)
	res.Err(t, "must not contain template syntax")
}

func TestE2E_Parse_TemplateSyntaxInLoopMatrixKeyRejected(t *testing.T) {
	// given a loop: matrix key containing template syntax, when parsed, then
	// it's rejected (why: var names must be static, at the matrix-key site
	// too)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - loop:
		          "{{.BAD}}": [a, b]
		        steps:
		          - run: echo hi
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.Fails(t)
	res.Err(t, "must not contain template syntax")
}

// Mutation: let config.stepKindOf keep the last of two kind keys
func TestE2E_Parse_StepWithRunAndSetRejected(t *testing.T) {
	// given a step with both run: and set:, when the file loads, then it
	// fails naming both keys (why: a step is one kind, and silently
	// dropping one of them hides a missing indent or dash)

	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: echo hi
		        set:
		          - A: b
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.Fails(t)
	res.Err(t, "run:", "set:")
	res.NotOut(t, "hi")
}

// Mutation: let config.stepKindOf keep the last of two kind keys
func TestE2E_Parse_StepWithLoopAndRunRejected(t *testing.T) {
	// given a loop: and a run: written at the same level, when the file
	// loads, then it fails naming both keys (why: the body belongs under
	// steps:, and running the run: once instead of looping is silent)

	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - loop: [x, y]
		        run: echo {{.ITEM}}
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.Fails(t)
	res.Err(t, "loop:", "run:")
}

// Mutation: drop the foreign-key loop in config.stepKindOf
func TestE2E_Parse_KeyForeignToStepKindRejected(t *testing.T) {
	// given into:, with: or soft: on a set: step, when the file loads, then
	// it fails naming the key and the kind (why: set: never reads them, so
	// keeping quiet would let a misplaced key look like it does something)
	cases := []struct{ key, line string }{
		{"into:", "into: [A]"},
		{"with:", "with: [{A: b}]"},
		{"soft:", "soft: true"},
	}
	for _, c := range cases {
		t.Run(c.key, func(t *testing.T) {
			// Arrange
			yml := `
				tasks:
				  t:
				    steps:
				      - set:
				          - A: b
				        ` + c.line + `
			`

			// Act
			res := Yml(t, yml, "t")

			// Assert
			res.Fails(t)
			res.Err(t, "set: step", c.key)
		})
	}
}

// Mutation: drop the foreign-key loop in config.stepKindOf
func TestE2E_Parse_UnknownStepKeyRejected(t *testing.T) {
	// given a step with a misspelt key, when the file loads, then it fails
	// naming the key (why: the step would otherwise run without it)

	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: echo hi
		        sfot: true
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.Fails(t)
	res.Err(t, "run: step", "sfot:")
}

func TestE2E_Parse_StepWithoutKindRejected(t *testing.T) {
	// given a step with only if:, when the file loads, then it fails listing
	// the step kinds (why: it would otherwise run an empty command)

	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - if: "true"
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.Fails(t)
	res.Err(t, "step needs one of", "run:", "loop:")
}
