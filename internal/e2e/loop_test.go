package e2e

import "testing"

func TestE2E_Loop_ListForm(t *testing.T) {
	// given loop: over a literal list, when executed, then it iterates
	// binding each item to ITEM (why: list form uses ITEM as its default
	// iterator name)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - loop: [alpha, beta, gamma]
		        steps:
		          - run: echo item={{.ITEM}}
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, "item=alpha", "item=beta", "item=gamma")
}

func TestE2E_Loop_BareVarTarget(t *testing.T) {
	// given loop: .VAR (bare, no {{ }}) where VAR is a real typed Array, when
	// executed, then it iterates the array's elements directly (why: an array
	// already typed by a set: literal must not be re-parsed from text)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - set:
		          - FILES: [x, y, z]
		      - loop: .FILES
		        steps:
		          - run: echo item={{.ITEM}}
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, "item=x", "item=y", "item=z")
}

func TestE2E_Loop_EmptyListRunsZeroIterations(t *testing.T) {
	// given loop: over an empty list, when executed, then it runs zero
	// iterations without erroring (why: nothing to process is a normal
	// outcome, e.g. no changed files)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: echo before
		      - loop: []
		        steps:
		          - run: echo item={{.ITEM}}
		      - run: echo after
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, "before", "after")
}

func TestE2E_Loop_ObjectFormBindsKeyAndValueInSortedOrder(t *testing.T) {
	// given loop: over a real typed Object, when executed, then it iterates
	// sorted keys binding KEY/VALUE (why: the object counterpart to list
	// iteration's ITEM, in a deterministic order)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - set:
		          - REGIONS: { us: us-east-1, eu: eu-west-1 }
		      - loop: .REGIONS
		        steps:
		          - run: echo {{.KEY}}={{.VALUE}}
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, "eu=eu-west-1", "us=us-east-1")
}

func TestE2E_Loop_StringThatMerelyLooksLikeJSONStaysAString(t *testing.T) {
	// given loop: over a plain string that starts with { but isn't valid
	// JSON, when executed, then it runs once with ITEM bound to the whole
	// string, rather than being re-sniffed as an object or erroring (why:
	// structure is sniffed exactly once, at capture — loop: must not
	// re-attempt it on a var that merely looks JSON-shaped)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - set:
		          - BAD: "{not valid json"
		      - loop: .BAD
		        steps:
		          - run: echo item={{.ITEM}}
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, "item={not valid json")
}

func TestE2E_Loop_ItemNotLeakedAfterLoop(t *testing.T) {
	// given ITEM not in scope before a list loop, when the loop completes,
	// then ITEM no longer exists afterward (why: the iterator must not leak
	// into the surrounding scope)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - loop: [a, b, c]
		        steps:
		          - run: echo item={{.ITEM}}
		      - run: echo after={{.ITEM | default "gone"}}
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, "item=a", "item=b", "item=c", "after=gone")
}

func TestE2E_Loop_PreexistingIterNameRestoredAfterLoop(t *testing.T) {
	// given ITEM already set before a list loop, when the loop completes,
	// then ITEM is restored to its prior value (why: loop: must not
	// permanently clobber a caller's variable that happens to share the
	// iterator's name)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - set:
		          - ITEM: original
		      - loop: [x]
		        steps:
		          - run: echo during={{.ITEM}}
		      - run: echo after={{.ITEM}}
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, "during=x", "after=original")
}

func TestE2E_Loop_MapFormKeyValueNotLeakedAfterLoop(t *testing.T) {
	// given KEY/VALUE not in scope before a map-form loop, when it completes,
	// then both are gone afterward (why: loop vars are scoped to the loop,
	// mirroring ITEM's cleanup)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - set:
		          - MAP: { a: "1" }
		      - loop: .MAP
		        steps:
		          - run: echo key={{.KEY}} value={{.VALUE}}
		      - run: echo after key={{.KEY | default "gone"}} value={{.VALUE | default "gone"}}
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, "key=a value=1", "after key=gone value=gone")
}

func TestE2E_Loop_MatrixSingleVarForm(t *testing.T) {
	// given loop: matrix form with a single named var, when executed, then it
	// iterates that var's list without needing a second key (why: the matrix
	// form doubles as a way to name the iterator)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - loop:
		          PLATFORM: [ubuntu, macos, windows]
		        steps:
		          - run: echo platform={{.PLATFORM}}
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, "platform=ubuntu", "platform=macos", "platform=windows")
}

// Mutation: reverse matrix nesting order in internal/runner/loop.go
func TestE2E_Loop_MatrixCartesianProductInKeyOrder(t *testing.T) {
	// given loop: matrix form with two vars, when executed, then it runs
	// the full cartesian product with the first declared key as the
	// outermost loop (why: nesting order follows key-declaration order, not
	// alphabetical or map-random order)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - loop:
		          PLATFORM: [ubuntu, macos]
		          DB: [postgres, sqlite]
		        steps:
		          - run: echo {{.PLATFORM}}/{{.DB}}
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t,
		"ubuntu/postgres", "ubuntu/sqlite",
		"macos/postgres", "macos/sqlite",
	)
}

// Mutation: reverse matrix nesting order in internal/runner/loop.go
func TestE2E_Loop_MatrixReversedKeyOrderChangesNesting(t *testing.T) {
	// given the same two matrix vars declared in the opposite order, when
	// executed, then the nesting reverses too (why: pins that ordering
	// follows declaration, not the var names)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - loop:
		          DB: [postgres, sqlite]
		          PLATFORM: [ubuntu, macos]
		        steps:
		          - run: echo {{.DB}}/{{.PLATFORM}}
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t,
		"postgres/ubuntu", "postgres/macos",
		"sqlite/ubuntu", "sqlite/macos",
	)
}

// Mutation: reverse matrix nesting order in internal/runner/loop.go
func TestE2E_Loop_MatrixThreeVarsAllCombinations(t *testing.T) {
	// given a three-var matrix, when executed, then every combination runs in
	// correct nesting order (why: matrix order follows the file's key order,
	// so output is predictable)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - loop:
		          OS: [linux, macos]
		          ARCH: [amd64, arm64]
		          DB: [pg]
		        steps:
		          - run: echo {{.OS}}/{{.ARCH}}/{{.DB}}
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t,
		"linux/amd64/pg", "linux/arm64/pg",
		"macos/amd64/pg", "macos/arm64/pg",
	)
}

func TestE2E_Loop_MatrixDynamicListFromVar(t *testing.T) {
	// given a matrix var whose list is a {{.VAR}} template resolving to a
	// real typed Array, when executed, then it resolves without re-parsing
	// from text (why: typed values must keep their type through templates)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - set:
		          - SERVERS: [web1, web2]
		      - loop:
		          NODE: "{{.SERVERS}}"
		        steps:
		          - run: echo node={{.NODE}}
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, "node=web1", "node=web2")
}

func TestE2E_Loop_MatrixIteratorVarsNotLeakedAfterLoop(t *testing.T) {
	// given matrix iterator vars not in scope before the loop, when it
	// completes, then none of them exist afterward (why: loop vars are scoped
	// to the loop)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - loop:
		          OS: [linux, mac]
		          ARCH: [amd64]
		        steps:
		          - run: echo {{.OS}}/{{.ARCH}}
		      - run: echo after os={{.OS | default "gone"}} arch={{.ARCH | default "gone"}}
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, "linux/amd64", "mac/amd64", "after os=gone arch=gone")
}

// Mutation: let literal.singleLeaf return a spread's template instead of erroring
func TestE2E_Loop_SpreadTargetErrors(t *testing.T) {
	// given loop: .A... (a spread outside any list), when the file loads,
	// then it errors rather than looping once over the text ".A..." (why: a
	// spread has no list to splice into outside a list element)

	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - set:
		          - A: [a, b]
		      - loop: .A...
		        steps:
		          - run: echo item={{.ITEM}}
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.Fails(t)
	res.Err(t, `".A..."`, "only works as a list element")
	res.NotOut(t, "item=")
}

func TestE2E_Loop_TextEndingInDotsStaysText(t *testing.T) {
	// given a step field holding plain text that ends in ..., when the task
	// runs, then the text is kept as written (why: only a reference followed
	// by ... is a spread)

	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - set:
		          - A: x
		      - run: echo hi
		        quiet: Loading...
		      - loop: ['{{ .A }}...']
		        steps:
		          - run: echo item={{.ITEM}}
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Out(t, "Loading...", "item=x...")
}
