# Go test shapes

Starting shapes for the situations in the skill's decision table. Adapt package names, identifiers and helpers to the package under test; where the package already has a helper for one of these, use that helper.

Contents: table-driven test, Bubbletea transition, `teatest` flow, golden helper, commands.

## Table-driven test

`t.Fatalf` stops a case whose error outcome is wrong, because the value is meaningless after that; `t.Errorf` reports a wrong value and lets the other cases run.

```go
func TestParsePort(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    int
		wantErr bool
	}{
		{name: "plain number", input: "8080", want: 8080},
		{name: "lowest valid", input: "1", want: 1},
		{name: "zero is rejected", input: "0", wantErr: true},
		{name: "not a number", input: "http", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParsePort(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParsePort(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("ParsePort(%q) = %d, want %d", tt.input, got, tt.want)
			}
		})
	}
}
```

## Bubbletea transition

Build the model, send one message to `Update`, type-assert the result and check the field that should have changed.

```go
func TestPickerEnterConfirmsSelection(t *testing.T) {
	m := newPicker([]string{"alpha", "beta"})

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})

	got, ok := next.(picker)
	if !ok {
		t.Fatalf("Update returned %T, want picker", next)
	}
	if !got.confirmed {
		t.Errorf("confirmed = false after Enter, want true")
	}
}
```

## teatest flow

Only for flows that need a running program. The final timeout is the deadline; the test has no sleeps.

```go
func TestPickerQuitsAfterConfirm(t *testing.T) {
	tm := teatest.NewTestModel(t, newPicker([]string{"alpha", "beta"}),
		teatest.WithInitialTermSize(80, 24))

	tm.Send(tea.KeyMsg{Type: tea.KeyDown})
	tm.Send(tea.KeyMsg{Type: tea.KeyEnter})
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))

	final, ok := tm.FinalModel(t).(picker)
	if !ok {
		t.Fatalf("final model is %T, want picker", tm.FinalModel(t))
	}
	if final.choice != "beta" {
		t.Errorf("choice = %q, want %q", final.choice, "beta")
	}
}
```

## Golden helper

```go
var update = flag.Bool("update", false, "rewrite golden files")

func checkGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name+".golden")
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatalf("write golden %s: %v", path, err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s: %v", path, err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from golden; rerun with -update and review the diff", name)
	}
}
```

## Commands

```bash
go test ./...                          # whole module
go test -v -run TestName ./pkg         # one test, verbose
go test -cover ./...                   # coverage per package
go test -short ./...                   # skip integration tests
go test ./internal/components -update  # example of a repository's own golden update path
```

The last line is one repository's update path; use the package and flag the current repository defines. After an update, review the diff and run the same test again without the flag.
