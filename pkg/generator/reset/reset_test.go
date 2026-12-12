package reset

import (
	"errors"
	"reflect"
	"testing"

	"github.com/EvgeniyAleksandrov/metrics-server/pkg/generator/reset/planner"
)

type plannerFunc func(dir string) (planner.Plan, error)

func (f plannerFunc) Plan(dir string) (planner.Plan, error) {
	return f(dir)
}

type validatorFunc func(dir string, plan planner.Plan) error

func (f validatorFunc) Validate(dir string, plan planner.Plan) error {
	return f(dir, plan)
}

type writerFunc func(plan planner.Plan) error

func (f writerFunc) Write(plan planner.Plan) error {
	return f(plan)
}

func TestRunUsesDependenciesInOrder(t *testing.T) {
	wantPlan := planner.Plan{Files: []planner.FileChange{{Path: "reset.gen.go", Content: []byte("generated")}}}
	var calls []string

	generator := NewReset(
		plannerFunc(func(dir string) (planner.Plan, error) {
			calls = append(calls, "plan")
			if dir != "fixture" {
				t.Fatalf("planner dir = %q, want fixture", dir)
			}
			return wantPlan, nil
		}),
		validatorFunc(func(dir string, plan planner.Plan) error {
			calls = append(calls, "validate")
			if dir != "fixture" {
				t.Fatalf("validator dir = %q, want fixture", dir)
			}
			if !reflect.DeepEqual(plan, wantPlan) {
				t.Fatalf("validator plan = %#v, want %#v", plan, wantPlan)
			}
			return nil
		}),
		writerFunc(func(plan planner.Plan) error {
			calls = append(calls, "write")
			if !reflect.DeepEqual(plan, wantPlan) {
				t.Fatalf("writer plan = %#v, want %#v", plan, wantPlan)
			}
			return nil
		}),
	)

	if err := generator.Run("fixture"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"plan", "validate", "write"}; !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
}

func TestRunStopsBeforeWriteOnError(t *testing.T) {
	planErr := errors.New("plan error")
	validateErr := errors.New("validate error")
	tests := []struct {
		name        string
		planErr     error
		validateErr error
		wantErr     error
		wantCalls   []string
	}{
		{name: "planner", planErr: planErr, wantErr: planErr, wantCalls: []string{"plan"}},
		{name: "validator", validateErr: validateErr, wantErr: validateErr, wantCalls: []string{"plan", "validate"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var calls []string
			generator := NewReset(
				plannerFunc(func(string) (planner.Plan, error) {
					calls = append(calls, "plan")
					return planner.Plan{}, test.planErr
				}),
				validatorFunc(func(string, planner.Plan) error {
					calls = append(calls, "validate")
					return test.validateErr
				}),
				writerFunc(func(planner.Plan) error {
					calls = append(calls, "write")
					return nil
				}),
			)

			if err := generator.Run("fixture"); !errors.Is(err, test.wantErr) {
				t.Fatalf("error = %v, want %v", err, test.wantErr)
			}
			if !reflect.DeepEqual(calls, test.wantCalls) {
				t.Fatalf("calls = %v, want %v", calls, test.wantCalls)
			}
		})
	}
}

func TestRunReturnsWriterError(t *testing.T) {
	writeErr := errors.New("write error")
	generator := NewReset(
		plannerFunc(func(string) (planner.Plan, error) { return planner.Plan{}, nil }),
		validatorFunc(func(string, planner.Plan) error { return nil }),
		writerFunc(func(planner.Plan) error { return writeErr }),
	)

	if err := generator.Run("fixture"); !errors.Is(err, writeErr) {
		t.Fatalf("error = %v, want %v", err, writeErr)
	}
}
