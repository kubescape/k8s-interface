package v1

import (
	"bytes"
	"encoding/json"
	"slices"
)

// oneOrMany reads a JSON list, or a single value as a list of one. IAM accepts
// both for the statements, actions and resources of a policy document.
type oneOrMany[T any] []T

func (o *oneOrMany[T]) UnmarshalJSON(data []byte) error {
	if bytes.Equal(data, []byte("null")) {
		return nil
	}
	if bytes.HasPrefix(data, []byte("[")) {
		return json.Unmarshal(data, (*[]T)(o))
	}
	var one T
	if err := json.Unmarshal(data, &one); err != nil {
		return err
	}
	*o = oneOrMany[T]{one}
	return nil
}

func (d *PolicyVersionDocument) UnmarshalJSON(data []byte) error {
	var document struct {
		Version   string
		Statement oneOrMany[Statement]
	}
	if err := json.Unmarshal(data, &document); err != nil {
		return err
	}
	*d = PolicyVersionDocument{Version: document.Version, Statement: document.Statement}
	return nil
}

func (s *Statement) UnmarshalJSON(data []byte) error {
	var statement struct {
		Effect   string
		Action   oneOrMany[string]
		Resource oneOrMany[string]
	}
	if err := json.Unmarshal(data, &statement); err != nil {
		return err
	}
	*s = Statement{Effect: statement.Effect, Action: statement.Action}
	switch {
	case len(statement.Resource) == 1:
		s.Resource = statement.Resource[0]
	case slices.Contains(statement.Resource, "*"):
		s.Resource = "*"
	}
	// Resource holds one value, so it stays empty for a list of several others.
	return nil
}
