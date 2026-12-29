package e2e

import "testing"

func TestE2E_Compare_StringVarAgainstStringLiteral(t *testing.T) {
	// given a String var, when compared eq against a matching string
	// literal, then true (why: guard — the original bug this override fixed)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - set:
		          - NAME: ada
		      - run: 'echo {{ eq .NAME "ada" }}'
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, "true")
}

func TestE2E_Compare_NumberVarAgainstNumericLiteral(t *testing.T) {
	// given a Number var (from an accessor on captured JSON), when compared
	// eq against a template numeric literal, then true (why: a literal 3
	// stringifies via coerce today, so comparing it against a real Number
	// errors "incompatible types for comparison: number, string")
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: printf '{"count":3}'
		        into:
		          - RESP: stdout
		      - set:
		          - COUNT: .RESP.count
		      - run: 'echo {{ eq .COUNT 3 }}'
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, `{"count":3}`, "true")
}

func TestE2E_Compare_NumericOrderingOnCapturedNumber(t *testing.T) {
	// given a Number var, when compared gt against a numeric literal, then
	// true (why: same literal-loses-its-kind bug, ordering variant)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: printf '{"count":3}'
		        into:
		          - RESP: stdout
		      - set:
		          - COUNT: .RESP.count
		      - run: 'echo {{ gt .COUNT 1 }}'
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, `{"count":3}`, "true")
}

func TestE2E_Compare_NumericStringsOrderNumerically(t *testing.T) {
	// given two CLI args that are numeric text (never structured — see
	// guide/structured-data.md), when compared lt, then ordering is numeric,
	// not lexical (why: "10" < "9" lexically, but 10 is not less than 9)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: 'echo {{ lt .A .B }}'
	`

	// Act
	res := Yml(t, yml, "t", "A=9", "B=10")

	// Assert
	res.OK(t)
	res.Lines(t, "true")
}

func TestE2E_Compare_BoolVarAgainstBoolLiteral(t *testing.T) {
	// given a Bool var (from an accessor), when compared eq against a bool
	// literal, then true (why: literal true stringifies via coerce today,
	// so comparing it against a real Bool errors)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: printf '{"active":true}'
		        into:
		          - RESP: stdout
		      - set:
		          - ACTIVE: .RESP.active
		      - run: 'echo {{ eq .ACTIVE true }}'
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, `{"active":true}`, "true")
}

func TestE2E_Compare_BoolVarAgainstQuotedText(t *testing.T) {
	// given the same Bool var, when compared eq against the quoted string
	// "true", then still true (why: comparison is lenient on representation
	// — a Bool's String() is "true"/"false", so it matches the text form too)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: printf '{"active":true}'
		        into:
		          - RESP: stdout
		      - set:
		          - ACTIVE: .RESP.active
		      - run: 'echo {{ eq .ACTIVE "true" }}'
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, `{"active":true}`, "true")
}

func TestE2E_Compare_LargeIntegersNotCollapsedByFloat(t *testing.T) {
	// given two distinct integers beyond float64's 2^53 exact-integer range,
	// when compared eq, then false (why: value.Value deliberately holds
	// json.Number, not float64, to avoid precision loss — routing comparison
	// through Float64() would silently collapse these to equal)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: printf '{"a":9007199254740993,"b":9007199254740992}'
		        into:
		          - RESP: stdout
		      - set:
		          - A: .RESP.a
		          - B: .RESP.b
		      - run: 'echo {{ eq .A .B }}'
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, `{"a":9007199254740993,"b":9007199254740992}`, "false")
}

func TestE2E_Compare_MissingVarEqualsEmptyString(t *testing.T) {
	// given a var never set, when compared eq against "", then true (why:
	// IsEmpty() treats a missing var and an explicit empty string alike
	// everywhere else in hobnob — comparison should too, rather than erroring
	// "incompatible types for comparison: nil, string")
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: 'echo {{ eq .MISSING "" }}'
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, "true")
}

func TestE2E_Compare_LenResultAgainstNumericLiteral(t *testing.T) {
	// given len's Number result, when compared gt against a numeric literal,
	// then true (why: len is a filter that returns a real Number — the same
	// literal-coercion bug breaks any {{ gt (.X | len) 0 }} guard)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - set:
		          - TAGS: [a, b]
		      - run: 'echo {{ gt (.TAGS | len) 0 }}'
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, "true")
}

func TestE2E_Compare_NeMirrorsEq(t *testing.T) {
	// given a String var, when compared ne against a non-matching literal,
	// then true (why: guard — ne is eq's negation, not independently broken)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - set:
		          - NAME: ada
		      - run: 'echo {{ ne .NAME "grace" }}'
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, "true")
}

func TestE2E_Compare_BoolOrderingRejected(t *testing.T) {
	// given two real Bool vars (from an accessor — a set: scalar literal like
	// "A: true" is a template, not a bare .VAR ref, so it renders as text,
	// not a Bool; see guide/structured-data.md), when compared lt, then the
	// run fails naming the unorderable kind (why: bools are equality-only,
	// matching text/template stdlib's own rule — false < true would be an
	// arbitrary invented ordering, not something JSON/shell semantics define)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: printf '{"a":true,"b":false}'
		        into:
		          - RESP: stdout
		      - set:
		          - A: .RESP.a
		          - B: .RESP.b
		      - run: 'echo {{ lt .A .B }}'
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.Fails(t)
	res.Err(t, "bool")
}

func TestE2E_Compare_StructuredValueRejected(t *testing.T) {
	// given two captured JSON objects, when compared eq, then the run fails
	// rather than silently comparing raw captured text (why: a captured
	// value's String() returns its original raw text verbatim — two
	// structurally-identical objects captured with different whitespace
	// would then compare unequal, which is worse than refusing)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: printf '{"a":1}'
		        into:
		          - X: stdout
		      - run: printf '{"a":1}'
		        into:
		          - Y: stdout
		      - run: 'echo {{ eq .X .Y }}'
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.Fails(t)
	res.Err(t, "object")
}

// Mutation: make asNumber assert Any().(string) instead of String()
func TestE2E_Compare_YAMLIntLiteralComparesNumerically(t *testing.T) {
	// given a YAML int nested in a set: map literal, when accessed and
	// compared eq against a numeric literal, then true (why: regression —
	// an accessor surfaces a Go int, not json.Number; asNumber's raw
	// Any().(string) assertion panics on it, recovered by text/template into
	// "interface conversion: interface {} is int, not string")
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - set:
		          - CFG: { port: 8080 }
		      - set:
		          - PORT: .CFG.port
		      - run: 'echo {{ eq .PORT 8080 }}'
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, "true")
}

func TestE2E_Compare_YAMLFloatLiteralOrdersNumerically(t *testing.T) {
	// given a YAML float nested in a set: map literal, when accessed and
	// compared gt against a numeric literal, then true (why: same
	// non-canonical-underlying-type bug as the int case, float variant)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - set:
		          - CFG: { ratio: 1.5 }
		      - set:
		          - RATIO: .CFG.ratio
		      - run: 'echo {{ gt .RATIO 1 }}'
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, "true")
}

func TestE2E_Compare_MixedIntFloatKeepsPrecision(t *testing.T) {
	// given a large integer beyond float64's 2^53 exact-integer range
	// compared against a non-integer, when compared gt, then ordering is
	// exact (why: routing both sides through Float64 whenever either side
	// isn't a clean integer collapses 9007199254740993 to …992, giving the
	// wrong answer — see TestE2E_Compare_LargeIntegersNotCollapsedByFloat for
	// the all-integer case this one complements)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: printf '{"a":9007199254740993,"b":9007199254740992.5}'
		        into:
		          - RESP: stdout
		      - set:
		          - A: .RESP.a
		          - B: .RESP.b
		      - run: 'echo {{ gt .A .B }}'
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, `{"a":9007199254740993,"b":9007199254740992.5}`, "true")
}

func TestE2E_Compare_InfAndNaNTextCompareAsText(t *testing.T) {
	// given two CLI args spelling non-JSON numeric text (Inf/Infinity), when
	// compared eq, then they're compared as text, not numerically (why:
	// strconv.ParseFloat accepts "inf"/"Infinity" case-insensitively, so the
	// old gate silently treated these as equal numbers)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: 'echo {{ eq .A .B }}'
	`

	// Act
	res := Yml(t, yml, "t", "A=inf", "B=Infinity")

	// Assert
	res.OK(t)
	res.Lines(t, "false")
}

func TestE2E_Compare_HexFloatTextComparesAsText(t *testing.T) {
	// given two CLI args, one hex-float text and one plain decimal text of
	// the same numeric value, when compared eq, then they're compared as
	// text, not numerically (why: strconv.ParseFloat accepts Go hex-float
	// syntax, which is not valid JSON number text)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: 'echo {{ eq .A .B }}'
	`

	// Act
	res := Yml(t, yml, "t", "A=0x10p0", "B=16")

	// Assert
	res.OK(t)
	res.Lines(t, "false")
}

func TestE2E_Compare_LeadingZerosCompareAsText(t *testing.T) {
	// given two CLI args, one with a leading zero, when compared eq, then
	// they're compared as text, not numerically (why: "007" is not valid
	// JSON number text — JSON numbers forbid leading zeros — so the numeric
	// gate must reject it even though strconv/big.Rat would happily parse it)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: 'echo {{ eq .A .B }}'
	`

	// Act
	res := Yml(t, yml, "t", "A=007", "B=7")

	// Assert
	res.OK(t)
	res.Lines(t, "false")
}

func TestE2E_Compare_LeOrdersNumerically(t *testing.T) {
	// given two numeric-text CLI args, when compared le, then numeric
	// ordering applies (why: le has no dedicated coverage today)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: 'echo {{ le .A .B }}'
	`

	// Act
	res := Yml(t, yml, "t", "A=9", "B=10")

	// Assert
	res.OK(t)
	res.Lines(t, "true")
}

func TestE2E_Compare_GeOrdersNumerically(t *testing.T) {
	// given two numeric-text CLI args, when compared ge, then numeric
	// ordering applies (why: ge has no dedicated coverage today)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: 'echo {{ ge .A .B }}'
	`

	// Act
	res := Yml(t, yml, "t", "A=9", "B=10")

	// Assert
	res.OK(t)
	res.Lines(t, "false")
}

func TestE2E_Compare_EqWithSingleArgumentErrors(t *testing.T) {
	// given eq called with only its first argument, when evaluated, then the
	// run fails naming the missing argument (why: stdlib's own eq errors
	// "missing argument for comparison" on this shape; templateEq's variadic
	// loop over zero args silently returned false instead)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - set:
		          - X: ada
		      - run: 'echo {{ eq .X }}'
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.Fails(t)
	res.Err(t, "argument")
}

func TestE2E_Compare_IfConditionGatesOnNumericComparison(t *testing.T) {
	// given a Number var, when a step's if: renders {{ gt .COUNT 1 }} into a
	// shell condition, then the step runs only when the comparison holds
	// (why: if:'s rendered true/false is executed as a shell builtin — see
	// hobnob.yml's own {{eq .OS "darwin"}} usage — so the template-level fix
	// must also hold end-to-end through a real if: gate)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: printf '{"count":3}'
		        into:
		          - RESP: stdout
		      - set:
		          - COUNT: .RESP.count
		      - run: echo gated
		        if: '{{ gt .COUNT 1 }}'
		      - run: echo skipped
		        if: '{{ lt .COUNT 1 }}'
	`

	// Act
	res := Yml(t, yml, "t")

	// Assert
	res.OK(t)
	res.Lines(t, `{"count":3}`, "gated")
}
