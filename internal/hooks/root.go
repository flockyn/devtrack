package hooks

// Condition returns the includeIf condition matching every repository under
// root, case-insensitive when foldCase is set. A leading ~ means home.
func Condition(root, home string, foldCase bool) (string, error) {
	return "", nil
}

// Conditions returns the conditions for roots, without duplicates, in order.
func Conditions(roots []string, home string, foldCase bool) ([]string, error) {
	return nil, nil
}
