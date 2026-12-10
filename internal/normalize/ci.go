package normalize

// FileChange builds the canonical action for one file changed by a pull request, as seen by CI.
func FileChange(rt Runtime, path string) Action {
	a := rt.wrap("ci", Body{Type: "file.write", Paths: []string{path}})
	a.Execution.Channel = "ci"
	return a
}
