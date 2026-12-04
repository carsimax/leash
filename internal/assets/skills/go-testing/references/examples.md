# Go testing examples

Read this when you need a starting shape for a test. Adapt names and helpers to the package you are in.

## Table-driven test

```go
func TestProcessInput(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "trims spaces", input: "  go ", want: "go"},
		{name: "rejects empty", input: "", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ProcessInput(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ProcessInput(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("ProcessInput(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
```

## Bubbletea state transition

```go
func TestModelUpdateEnter(t *testing.T) {
	m := NewModel()
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	got := next.(Model)
	if got.Screen != ScreenConfirm {
		t.Errorf("Screen = %v, want %v after enter", got.Screen, ScreenConfirm)
	}
}
```

## Interactive flow with teatest

```go
func TestFlow(t *testing.T) {
	tm := teatest.NewTestModel(t, NewModel(), teatest.WithInitialTermSize(80, 24))
	tm.Send(tea.KeyMsg{Type: tea.KeyEnter})
	tm.Send(tea.KeyMsg{Type: tea.KeyCtrlC})
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))
	final := tm.FinalModel(t).(Model)
	if !final.Done {
		t.Error("model did not finish the flow")
	}
}
```

## Golden file

```go
var update = flag.Bool("update", false, "rewrite golden files")

func assertGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("output differs from %s; rerun with -update and review the diff", path)
	}
}
```

## Commands

- `go test ./...` runs everything.
- `go test -v -run TestName ./pkg` runs one test verbosely.
- `go test -cover ./...` reports coverage.
- `go test ./internal/components -update` regenerates that package's goldens; review the diff, then run without `-update`.
- `go test -short ./...` skips integration tests.
