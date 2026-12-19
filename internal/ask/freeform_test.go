package ask

import "testing"

func TestQuestion_Judge_TypedTextOnAMenu(t *testing.T) {
	// given a closed and a freeform menu, when typed text that isn't an option, with spaces around it, is judged, then the closed one refuses it and the freeform one takes it trimmed
	// (why: only freeform: opens a menu to typed answers)
	// Arrange
	closed := Question{Options: []string{"main", "develop"}}
	open := closed
	open.Freeform = true

	// Act
	refused := closed.Judge(Answer{Text: " fix/x "})
	taken := open.Judge(Answer{Text: " fix/x "})

	// Assert
	if refused.Refusal != `"fix/x" is not one of the options` {
		t.Errorf("closed refusal = %q", refused.Refusal)
	}
	if taken.Refusal != "" || taken.Value.String() != "fix/x" {
		t.Errorf("freeform verdict = %+v, want fix/x", taken)
	}
}

func TestQuestion_Judge_TypedTextEqualToAnOptionIsThatOption(t *testing.T) {
	// given a closed menu, when typed text equal to an option is judged, then that option is the answer
	// (why: text equal to an option is that option)
	// Arrange
	q := Question{Options: []string{"main", "develop"}}

	// Act
	verdict := q.Judge(Answer{Text: " main "})

	// Assert
	if verdict.Refusal != "" || verdict.Value.String() != "main" {
		t.Errorf("verdict = %+v, want main", verdict)
	}
}
