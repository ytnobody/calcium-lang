package vm

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ytnobody/calcium-lang/pkg/ast"
	"github.com/ytnobody/calcium-lang/pkg/bytecode"
	"github.com/ytnobody/calcium-lang/pkg/compiler"
	"github.com/ytnobody/calcium-lang/pkg/lexer"
	"github.com/ytnobody/calcium-lang/pkg/parser"
	"github.com/ytnobody/calcium-lang/pkg/value"
)

type vmTestCase struct {
	input    string
	expected interface{}
}

func runVmTests(t *testing.T, tests []vmTestCase) {
	t.Helper()

	for _, tt := range tests {
		program := parse(tt.input)

		comp := compiler.New()
		err := comp.Compile(program)
		if err != nil {
			t.Fatalf("compiler error for %q: %s", tt.input, err)
		}

		vm := New(comp.Constants())
		vm.SetSecretWritePolicy([]string{"entry"})
		err = vm.Run(comp.Bytecode().Instructions)
		if err != nil {
			t.Fatalf("vm error for %q: %s", tt.input, err)
		}

		stackElem := vm.LastPoppedStackElem()
		testExpectedValue(t, tt.expected, stackElem)
	}
}

func runVmErrorTests(t *testing.T, inputs []string) {
	t.Helper()
	for _, input := range inputs {
		program := parse(input)
		comp := compiler.New()
		if err := comp.Compile(program); err != nil {
			t.Fatalf("compiler error for %q: %s", input, err)
		}
		vm := New(comp.Constants())
		if err := vm.Run(comp.Bytecode().Instructions); err == nil {
			t.Errorf("expected runtime error for %q", input)
		}
	}
}

func parse(input string) *ast.Program {
	l := lexer.New(input)
	p := parser.New(l)
	return p.ParseProgram()
}

func testExpectedValue(t *testing.T, expected interface{}, actual value.Value) {
	t.Helper()

	switch expected := expected.(type) {
	case int:
		testIntegerValue(t, int64(expected), actual)
	case int64:
		testIntegerValue(t, expected, actual)
	case float64:
		testFloatValue(t, expected, actual)
	case bool:
		testBooleanValue(t, expected, actual)
	case string:
		testStringValue(t, expected, actual)
	case []int:
		arr := actual.AsArray()
		if len(arr) != len(expected) {
			t.Errorf("wrong array length. want=%d, got=%d", len(expected), len(arr))
			return
		}
		for i, elem := range expected {
			testIntegerValue(t, int64(elem), arr[i])
		}
	case []interface{}:
		if actual.Type != value.TYPE_ARRAY {
			t.Errorf("expected array, got %s", actual.Type)
			return
		}
		arr := actual.AsArray()
		if len(arr) != len(expected) {
			t.Errorf("wrong array length. want=%d, got=%d", len(expected), len(arr))
			return
		}
		for i, elem := range expected {
			testExpectedValue(t, elem, arr[i])
		}
	case nil:
		if actual.Type != value.TYPE_INVALID {
			t.Errorf("object is not Null: %T (%+v)", actual, actual)
		}
	}
}

func testIntegerValue(t *testing.T, expected int64, actual value.Value) {
	t.Helper()

	if actual.Type != value.TYPE_INT {
		t.Errorf("object is not Integer. got=%s (%+v)", actual.Type, actual)
		return
	}

	if actual.AsInt() != expected {
		t.Errorf("object has wrong value. want=%d, got=%d", expected, actual.AsInt())
	}
}

func testFloatValue(t *testing.T, expected float64, actual value.Value) {
	t.Helper()

	if actual.Type != value.TYPE_FLOAT {
		t.Errorf("object is not Float. got=%s (%+v)", actual.Type, actual)
		return
	}

	if actual.AsFloat() != expected {
		t.Errorf("object has wrong value. want=%f, got=%f", expected, actual.AsFloat())
	}
}

func testBooleanValue(t *testing.T, expected bool, actual value.Value) {
	t.Helper()

	if actual.Type != value.TYPE_BOOL {
		t.Errorf("object is not Boolean. got=%s (%+v)", actual.Type, actual)
		return
	}

	if actual.AsBool() != expected {
		t.Errorf("object has wrong value. want=%t, got=%t", expected, actual.AsBool())
	}
}

func testStringValue(t *testing.T, expected string, actual value.Value) {
	t.Helper()

	if actual.Type != value.TYPE_STRING {
		t.Errorf("object is not String. got=%s (%+v)", actual.Type, actual)
		return
	}

	if actual.AsString() != expected {
		t.Errorf("object has wrong value. want=%q, got=%q", expected, actual.AsString())
	}
}

func TestIntegerArithmetic(t *testing.T) {
	tests := []vmTestCase{
		{"1;", 1},
		{"2;", 2},
		{"1 + 2;", 3},
		{"1 - 2;", -1},
		{"2 * 3;", 6},
		{"4 / 2;", 2.0}, // Division always returns float
		{"5 % 3;", 2},
		{"2 ** 3;", 8},
		{"-5;", -5},
		{"5 + 5 + 5 + 5 - 10;", 10},
		{"2 * 2 * 2 * 2 * 2;", 32},
		{"5 * 2 + 10;", 20},
		{"5 + 2 * 10;", 25},
		{"(5 + 10 * 2 + 15 / 3) * 2 + -10;", 50.0},
	}

	runVmTests(t, tests)
}

func TestBooleanExpressions(t *testing.T) {
	tests := []vmTestCase{
		{"true;", true},
		{"false;", false},
		{"1 < 2;", true},
		{"1 > 2;", false},
		{"1 < 1;", false},
		{"1 > 1;", false},
		{"1 == 1;", true},
		{"1 != 1;", false},
		{"1 == 2;", false},
		{"1 != 2;", true},
		{"true == true;", true},
		{"false == false;", true},
		{"true == false;", false},
		{"true != false;", true},
		{"(1 < 2) == true;", true},
		{"(1 < 2) == false;", false},
		{"(1 > 2) == true;", false},
		{"(1 > 2) == false;", true},
		{"!true;", false},
		{"!false;", true},
		{"!!true;", true},
		{"!!false;", false},
		{"1 <= 2;", true},
		{"2 <= 2;", true},
		{"3 <= 2;", false},
		{"1 >= 2;", false},
		{"2 >= 2;", true},
		{"3 >= 2;", true},
	}

	runVmTests(t, tests)
}

func TestLogicalOperators(t *testing.T) {
	tests := []vmTestCase{
		{"true && true;", true},
		{"true && false;", false},
		{"false && true;", false},
		{"false && false;", false},
		{"true || true;", true},
		{"true || false;", true},
		{"false || true;", true},
		{"false || false;", false},
	}

	runVmTests(t, tests)
}

func TestStringExpressions(t *testing.T) {
	tests := []vmTestCase{
		{`"hello";`, "hello"},
		{`"hello" + " " + "world";`, "hello world"},
	}

	runVmTests(t, tests)
}

func TestGlobalAssignment(t *testing.T) {
	tests := []vmTestCase{
		{"x = 1; x;", 1},
		{"x = 1; y = 2; x + y;", 3},
		{"x = 1; y = x + 1; y;", 2},
	}

	runVmTests(t, tests)
}

func TestReassignmentRejected(t *testing.T) {
	tests := []string{
		"x = 1; x = 2;",
		"x = 1; x = x + 1;",
	}

	for _, input := range tests {
		program := parse(input)
		comp := compiler.New()
		err := comp.Compile(program)
		if err == nil {
			t.Errorf("expected compile error for %q, got none", input)
		}
	}
}

func TestArrayLiterals(t *testing.T) {
	tests := []vmTestCase{
		{"[1, 2, 3];", []int{1, 2, 3}},
		{"[1 + 2, 3 * 4, 5 - 6];", []int{3, 12, -1}},
	}

	runVmTests(t, tests)
}

func TestArrayIndex(t *testing.T) {
	tests := []vmTestCase{
		{"[1, 2, 3][0];", 1},
		{"[1, 2, 3][1];", 2},
		{"[1, 2, 3][2];", 3},
		{"i = 0; [1][i];", 1},
		{"[1, 2, 3][1 + 1];", 3},
		{"arr = [1, 2, 3]; arr[0];", 1},
		{"arr = [1, 2, 3]; arr[0] + arr[1] + arr[2];", 6},
		{"arr = [1, 2, 3]; i = arr[0]; arr[i];", 2},
	}

	runVmTests(t, tests)
}

func TestArrayOutOfBounds(t *testing.T) {
	runVmErrorTests(t, []string{
		"[1, 2, 3][99];",
		"[1, 2, 3][-1];",
	})
}

func TestFunctions(t *testing.T) {
	tests := []vmTestCase{
		{
			input:    "func five() = 5; five();",
			expected: 5,
		},
		{
			input:    "func double(x) = x * 2; double(5);",
			expected: 10,
		},
		{
			input:    "func add(a, b) = a + b; add(5, 10);",
			expected: 15,
		},
		{
			input:    "func add(a, b) = a + b; add(5 + 5, add(5, 5));",
			expected: 20,
		},
		{
			input: `
				func outer() = 1;
				func middle() = outer();
				func inner() = middle();
				inner();
			`,
			expected: 1,
		},
	}

	runVmTests(t, tests)
}

func TestFunctionOverloading(t *testing.T) {
	tests := []vmTestCase{
		// Basic overload: same name, different arity
		{
			input:    "func add(a) = a; func add(a, b) = a + b; add(5);",
			expected: 5,
		},
		{
			input:    "func add(a) = a; func add(a, b) = a + b; add(5, 10);",
			expected: 15,
		},
		// Three overloads
		{
			input: `
				func greet() = "hello";
				func greet(name) = concat("hello ", name);
				func greet(first, last) = concat(concat(concat("hello ", first), " "), last);
				greet();
			`,
			expected: "hello",
		},
		{
			input: `
				func greet() = "hello";
				func greet(name) = concat("hello ", name);
				func greet(first, last) = concat(concat(concat("hello ", first), " "), last);
				greet("world");
			`,
			expected: "hello world",
		},
		{
			input: `
				func greet() = "hello";
				func greet(name) = concat("hello ", name);
				func greet(first, last) = concat(concat(concat("hello ", first), " "), last);
				greet("John", "Doe");
			`,
			expected: "hello John Doe",
		},
		// Overloaded functions with arithmetic
		{
			input: `
				func sum(a) = a;
				func sum(a, b) = a + b;
				func sum(a, b, c) = a + b + c;
				sum(1) + sum(2, 3) + sum(4, 5, 6);
			`,
			expected: 21,
		},
		// Overloaded function calling another overload
		{
			input: `
				func f(x) = x * 2;
				func f(x, y) = f(x) + f(y);
				f(3, 4);
			`,
			expected: 14,
		},
	}

	runVmTests(t, tests)
}

func TestFunctionOverloadingError(t *testing.T) {
	// Calling with an arity that doesn't match any overload should error
	input := "func add(a) = a; func add(a, b) = a + b; add(1, 2, 3);"
	program := parse(input)

	comp := compiler.New()
	err := comp.Compile(program)
	if err != nil {
		t.Fatalf("compiler error: %s", err)
	}

	vm := New(comp.Constants())
	err = vm.Run(comp.Bytecode().Instructions)
	if err == nil {
		t.Fatal("expected error for mismatched overload arity, got none")
	}
	if !strings.Contains(err.Error(), "no overload") {
		t.Fatalf("expected 'no overload' error, got: %s", err)
	}
}

func TestFunctionsWithLocalBindings(t *testing.T) {
	tests := []vmTestCase{
		{
			input: `
				func f() = {
					x = 5;
					x;
				};
				f();
			`,
			expected: 5,
		},
	}

	// These tests require block expressions which aren't implemented yet
	// Skip for now
	_ = tests
}

func TestRecursiveFunctions(t *testing.T) {
	tests := []vmTestCase{
		{
			input: `
				func countDown(x) =
					match x
						0 => 0
						_ => countDown(x - 1);
				countDown(5);
			`,
			expected: 0,
		},
		{
			input: `
				func factorial(n) =
					match n
						0 => 1
						_ => n * factorial(n - 1);
				factorial(5);
			`,
			expected: 120,
		},
	}

	runVmTests(t, tests)
}

func TestLambdaExpressions(t *testing.T) {
	tests := []vmTestCase{
		{
			input:    "f = x => x * 2; f(5);",
			expected: 10,
		},
		{
			input:    "f = (x, y) => x + y; f(3, 4);",
			expected: 7,
		},
		{
			input:    "f = () => 42; f();",
			expected: 42,
		},
	}

	runVmTests(t, tests)
}

func TestMatchExpression(t *testing.T) {
	tests := []vmTestCase{
		{
			input:    "match 1 1 => 10 2 => 20 _ => 0;",
			expected: 10,
		},
		{
			input:    "match 2 1 => 10 2 => 20 _ => 0;",
			expected: 20,
		},
		{
			input:    "match 99 1 => 10 2 => 20 _ => 0;",
			expected: 0,
		},
		{
			input:    "x = 5; match x 1 => 10 5 => 50 _ => 0;",
			expected: 50,
		},
	}

	runVmTests(t, tests)
}

func TestMatchGuardClause(t *testing.T) {
	tests := []vmTestCase{
		// Basic guard clause: bind variable and check condition
		{
			input:    `match 5 x if x > 0 => "positive" _ => "non-positive";`,
			expected: "positive",
		},
		// Guard clause with negative number falls through to default
		{
			input:    `match -3 x if x > 0 => "positive" _ => "non-positive";`,
			expected: "non-positive",
		},
		// Guard with equality check
		{
			input:    `match 42 x if x == 42 => "answer" _ => "other";`,
			expected: "answer",
		},
		// Multiple guard clauses
		{
			input:    `match 15 x if x > 10 => "big" x if x > 0 => "small" _ => "zero-or-neg";`,
			expected: "big",
		},
		// Guard mixed with exact match
		{
			input:    `match 1 0 => "zero" x if x > 0 => "positive" _ => "negative";`,
			expected: "positive",
		},
		// Guard with exact match first
		{
			input:    `match 0 0 => "zero" x if x > 0 => "positive" _ => "negative";`,
			expected: "zero",
		},
	}

	runVmTests(t, tests)
}

func TestPipeOperator(t *testing.T) {
	tests := []vmTestCase{
		{
			input:    "func double(x) = x * 2; 5 |> double;",
			expected: 10,
		},
		{
			input:    "func add1(x) = x + 1; func double(x) = x * 2; 5 |> add1 |> double;",
			expected: 12,
		},
		{
			input:    "5 |> (x => x * 2);",
			expected: 10,
		},
		{
			input:    "10 |> (x => x + 5) |> (x => x * 2);",
			expected: 30,
		},
	}

	runVmTests(t, tests)
}

func TestEffectPipeOperator(t *testing.T) {
	tests := []vmTestCase{
		{
			input:    "func! save(x) = x * 2; 5 !> save;",
			expected: nil, // Returns success(10)
		},
	}

	// Effect pipe returns success/failure, need special handling
	for _, tt := range tests {
		program := parse(tt.input)

		comp := compiler.New()
		err := comp.Compile(program)
		if err != nil {
			t.Fatalf("compiler error: %s", err)
		}

		vm := New(comp.Constants())
		err = vm.Run(comp.Bytecode().Instructions)
		if err != nil {
			t.Fatalf("vm error: %s", err)
		}

		result := vm.LastPoppedStackElem()
		if !result.IsSuccess() {
			t.Errorf("expected success, got %s", result.Type)
		}
		inner := result.AsSuccess()
		if inner.AsInt() != 10 {
			t.Errorf("expected 10, got %d", inner.AsInt())
		}
	}
}

func TestSpreadOperator(t *testing.T) {
	tests := []vmTestCase{
		{
			input:    "func add(a, b) = a + b; [3, 4]... |> add;",
			expected: 7,
		},
		{
			input:    "func sum3(a, b, c) = a + b + c; [1, 2, 3]... |> sum3;",
			expected: 6,
		},
	}

	runVmTests(t, tests)
}

func TestErrorHandling(t *testing.T) {
	tests := []struct {
		input    string
		expected interface{}
	}{
		{
			// Success case: extract value
			input:    `success(42) !? { success(r) => r failure(e) => 0 };`,
			expected: int64(42),
		},
		{
			// Failure case: handle error
			input:    `failure("error") !? { success(r) => r failure(e) => 0 };`,
			expected: int64(0),
		},
		{
			// Effect function with success handling
			input: `
				func! getData() = 100;
				getData() !? {
					success(r) => r * 2
					failure(e) => 0
				};
			`,
			expected: int64(200),
		},
	}

	for _, tt := range tests {
		program := parse(tt.input)

		comp := compiler.New()
		err := comp.Compile(program)
		if err != nil {
			t.Fatalf("compiler error for %q: %s", tt.input, err)
		}

		vm := New(comp.Constants())
		err = vm.Run(comp.Bytecode().Instructions)
		if err != nil {
			t.Fatalf("vm error for %q: %s", tt.input, err)
		}

		result := vm.LastPoppedStackElem()
		if result.Type != value.TYPE_INT {
			t.Errorf("expected int, got %s for %q", result.Type, tt.input)
			continue
		}
		if result.AsInt() != tt.expected.(int64) {
			t.Errorf("expected %d, got %d for %q", tt.expected, result.AsInt(), tt.input)
		}
	}
}

func TestParameterConstraints(t *testing.T) {
	tests := []struct {
		input         string
		expectSuccess bool
		expectedValue int64
	}{
		{
			// Constraint passes
			input: `
				constraint Positive(n) = n > 0;
				func double(x: Positive?) = x * 2;
				double(5);
			`,
			expectSuccess: true,
			expectedValue: 10,
		},
		{
			// Constraint fails (use identity function to bypass static check)
			input: `
				constraint Positive(n) = n > 0;
				func double(x: Positive?) = x * 2;
				func identity(x) = x;
				double(identity(-5));
			`,
			expectSuccess: false,
			expectedValue: -5,
		},
		{
			// Multiple parameters, one constrained
			input: `
				constraint Positive(n) = n > 0;
				func add(a: Positive?, b) = a + b;
				add(5, 3);
			`,
			expectSuccess: true,
			expectedValue: 8,
		},
		{
			// Multiple parameters, both constrained, first fails (use identity to bypass static check)
			input: `
				constraint Positive(n) = n > 0;
				func add(a: Positive?, b: Positive?) = a + b;
				func identity(x) = x;
				add(identity(-1), 3);
			`,
			expectSuccess: false,
			expectedValue: -1,
		},
	}

	for _, tt := range tests {
		program := parse(tt.input)

		comp := compiler.New()
		err := comp.Compile(program)
		if err != nil {
			t.Fatalf("compiler error for %q: %s", tt.input, err)
		}

		vm := New(comp.Constants())
		err = vm.Run(comp.Bytecode().Instructions)
		if err != nil {
			t.Fatalf("vm error for %q: %s", tt.input, err)
		}

		result := vm.LastPoppedStackElem()

		if tt.expectSuccess {
			if !result.IsSuccess() {
				t.Errorf("expected success for %q, got %s (%v)", tt.input, result.Type, result)
				continue
			}
			inner := result.AsSuccess()
			if inner.AsInt() != tt.expectedValue {
				t.Errorf("expected %d for %q, got %d", tt.expectedValue, tt.input, inner.AsInt())
			}
		} else {
			if !result.IsFailure() {
				t.Errorf("expected failure for %q, got %s (%v)", tt.input, result.Type, result)
				continue
			}
			inner := result.AsFailure()
			if inner.AsInt() != tt.expectedValue {
				t.Errorf("expected %d for %q, got %d", tt.expectedValue, tt.input, inner.AsInt())
			}
		}
	}
}

func TestConstraintCheck(t *testing.T) {
	tests := []struct {
		input         string
		expectSuccess bool
		expectedValue int64
	}{
		{
			// Constraint passes
			input:         "constraint Positive(n) = n > 0; 5 |> Positive?;",
			expectSuccess: true,
			expectedValue: 5,
		},
		{
			// Constraint fails
			input:         "constraint Positive(n) = n > 0; -3 |> Positive?;",
			expectSuccess: false,
			expectedValue: -3,
		},
		{
			// Multiple constraints chained
			input:         "constraint Even(n) = n % 2 == 0; 4 |> Even?;",
			expectSuccess: true,
			expectedValue: 4,
		},
		{
			// Constraint with complex condition
			input:         "constraint InRange(n) = n >= 0 && n <= 100; 50 |> InRange?;",
			expectSuccess: true,
			expectedValue: 50,
		},
		{
			// Constraint fails complex condition
			input:         "constraint InRange(n) = n >= 0 && n <= 100; 150 |> InRange?;",
			expectSuccess: false,
			expectedValue: 150,
		},
	}

	for _, tt := range tests {
		program := parse(tt.input)

		comp := compiler.New()
		err := comp.Compile(program)
		if err != nil {
			t.Fatalf("compiler error for %q: %s", tt.input, err)
		}

		vm := New(comp.Constants())
		err = vm.Run(comp.Bytecode().Instructions)
		if err != nil {
			t.Fatalf("vm error for %q: %s", tt.input, err)
		}

		result := vm.LastPoppedStackElem()

		if tt.expectSuccess {
			if !result.IsSuccess() {
				t.Errorf("expected success for %q, got %s", tt.input, result.Type)
				continue
			}
			inner := result.AsSuccess()
			if inner.AsInt() != tt.expectedValue {
				t.Errorf("expected %d for %q, got %d", tt.expectedValue, tt.input, inner.AsInt())
			}
		} else {
			if !result.IsFailure() {
				t.Errorf("expected failure for %q, got %s", tt.input, result.Type)
				continue
			}
			inner := result.AsFailure()
			if inner.AsInt() != tt.expectedValue {
				t.Errorf("expected %d for %q, got %d", tt.expectedValue, tt.input, inner.AsInt())
			}
		}
	}
}

func TestSuccessFailure(t *testing.T) {
	tests := []vmTestCase{
		{
			input:    "success(42);",
			expected: nil, // Special handling needed
		},
		{
			input:    "failure(\"error\");",
			expected: nil, // Special handling needed
		},
	}

	for i, tt := range tests {
		program := parse(tt.input)

		comp := compiler.New()
		err := comp.Compile(program)
		if err != nil {
			t.Fatalf("compiler error: %s", err)
		}

		vm := New(comp.Constants())
		err = vm.Run(comp.Bytecode().Instructions)
		if err != nil {
			t.Fatalf("vm error: %s", err)
		}

		result := vm.LastPoppedStackElem()
		if i == 0 {
			if !result.IsSuccess() {
				t.Errorf("expected success, got %s", result.Type)
			}
			if result.AsSuccess().AsInt() != 42 {
				t.Errorf("expected 42, got %v", result.AsSuccess())
			}
		} else {
			if !result.IsFailure() {
				t.Errorf("expected failure, got %s", result.Type)
			}
			if result.AsFailure().AsString() != "error" {
				t.Errorf("expected 'error', got %v", result.AsFailure())
			}
		}
	}
}

func TestErrorPropPipe(t *testing.T) {
	t.Run("propagates success value", func(t *testing.T) {
		// When the function returns success, |>? unwraps and continues
		input := `
func wrap_success(x) = success(x * 2);
result = 5 |>? wrap_success;
result;
`
		program := parse(input)
		comp := compiler.New()
		err := comp.Compile(program)
		if err != nil {
			t.Fatalf("compiler error: %s", err)
		}
		vm := New(comp.Constants())
		err = vm.Run(comp.Bytecode().Instructions)
		if err != nil {
			t.Fatalf("vm error: %s", err)
		}
		result := vm.LastPoppedStackElem()
		if result.AsInt() != 10 {
			t.Errorf("expected 10, got %v (type %s)", result, result.Type)
		}
	})

	t.Run("propagates failure on early return", func(t *testing.T) {
		// When the function returns failure, |>? causes the enclosing function to return failure
		input := `
func always_fail(x) = failure("oops");
func process(x) = x |>? always_fail;
process(42);
`
		program := parse(input)
		comp := compiler.New()
		err := comp.Compile(program)
		if err != nil {
			t.Fatalf("compiler error: %s", err)
		}
		vm := New(comp.Constants())
		err = vm.Run(comp.Bytecode().Instructions)
		if err != nil {
			t.Fatalf("vm error: %s", err)
		}
		result := vm.LastPoppedStackElem()
		if !result.IsFailure() {
			t.Errorf("expected failure, got %s (%v)", result.Type, result)
		}
		if result.AsFailure().AsString() != "oops" {
			t.Errorf("expected 'oops', got %v", result.AsFailure())
		}
	})

	t.Run("chained propagation stops at first failure", func(t *testing.T) {
		// Chain: ok_step succeeds (returns success(n+1)), fail_step always fails.
		// The |>? for fail_step should cause process to return failure immediately.
		input := `
func ok_step(x) = success(x + 1);
func fail_step(x) = failure("failed");
func process(n) = n |>? ok_step |>? fail_step;
process(10);
`
		program := parse(input)
		comp := compiler.New()
		err := comp.Compile(program)
		if err != nil {
			t.Fatalf("compiler error: %s", err)
		}
		vm := New(comp.Constants())
		err = vm.Run(comp.Bytecode().Instructions)
		if err != nil {
			t.Fatalf("vm error: %s", err)
		}
		result := vm.LastPoppedStackElem()
		if !result.IsFailure() {
			t.Errorf("expected failure, got %s (%v)", result.Type, result)
		}
	})
}

func TestBuiltinLen(t *testing.T) {
	tests := []vmTestCase{
		{`len("hello");`, 5},
		{`len("");`, 0},
		{`len([1, 2, 3]);`, 3},
		{`len([]);`, 0},
	}
	runVmTests(t, tests)
}

func TestBuiltinConcat(t *testing.T) {
	tests := []vmTestCase{
		{`concat("hello", " ", "world");`, "hello world"},
		{`concat("a", "b", "c");`, "abc"},
	}
	runVmTests(t, tests)
}

func TestBuiltinToString(t *testing.T) {
	tests := []vmTestCase{
		{`to_string(42);`, "42"},
		{`to_string(true);`, "true"},
		{`to_string(false);`, "false"},
	}
	runVmTests(t, tests)
}

func TestBuiltinGet(t *testing.T) {
	tests := []vmTestCase{
		{`match get([1, 2, 3], 0) Maybe.Some(v) => v Maybe.None => 0;`, 1},
		{`match get([1, 2, 3], 2) Maybe.Some(v) => v Maybe.None => 0;`, 3},
		{`get([1, 2, 3], 5, 99);`, 99}, // default value
		{`match get([1, 2, 3], 5) Maybe.Some(v) => v Maybe.None => 99;`, 99},
	}
	runVmTests(t, tests)
}

func TestBuiltinHas(t *testing.T) {
	tests := []vmTestCase{
		{`has([1, 2, 3], 2);`, true},
		{`has([1, 2, 3], 5);`, false},
		{`has(["a", "b"], "a");`, true},
	}
	runVmTests(t, tests)
}

func TestBuiltinHeadTail(t *testing.T) {
	tests := []vmTestCase{
		{`match head([1, 2, 3]) Maybe.Some(v) => v Maybe.None => 0;`, 1},
		{`match head([42]) Maybe.Some(v) => v Maybe.None => 0;`, 42},
		{`match head([]) Maybe.Some(v) => v Maybe.None => 99;`, 99},
	}
	runVmTests(t, tests)

	// Test tail separately (returns array)
	input := `tail([1, 2, 3]);`
	program := parse(input)
	comp := compiler.New()
	comp.Compile(program)
	vm := New(comp.Constants())
	vm.Run(comp.Bytecode().Instructions)
	result := vm.LastPoppedStackElem()

	if result.Type != value.TYPE_ARRAY {
		t.Fatalf("expected array, got %s", result.Type)
	}
	arr := result.AsArray()
	if len(arr) != 2 {
		t.Fatalf("expected 2 elements, got %d", len(arr))
	}
	if arr[0].AsInt() != 2 || arr[1].AsInt() != 3 {
		t.Errorf("expected [2, 3], got %v", arr)
	}
}

func TestBuiltinPush(t *testing.T) {
	input := `push([1, 2], 3);`
	program := parse(input)
	comp := compiler.New()
	comp.Compile(program)
	vm := New(comp.Constants())
	vm.Run(comp.Bytecode().Instructions)
	result := vm.LastPoppedStackElem()

	if result.Type != value.TYPE_ARRAY {
		t.Fatalf("expected array, got %s", result.Type)
	}
	arr := result.AsArray()
	if len(arr) != 3 {
		t.Fatalf("expected 3 elements, got %d", len(arr))
	}
	if arr[0].AsInt() != 1 || arr[1].AsInt() != 2 || arr[2].AsInt() != 3 {
		t.Errorf("expected [1, 2, 3], got %v", arr)
	}
}

func TestBuiltinRange(t *testing.T) {
	tests := []struct {
		input    string
		expected []int64
	}{
		{`range(5);`, []int64{0, 1, 2, 3, 4}},
		{`range(2, 5);`, []int64{2, 3, 4}},
		{`range(0, 10, 2);`, []int64{0, 2, 4, 6, 8}},
		{`range(5, 0, -1);`, []int64{5, 4, 3, 2, 1}},
	}

	for _, tt := range tests {
		program := parse(tt.input)
		comp := compiler.New()
		comp.Compile(program)
		vm := New(comp.Constants())
		vm.Run(comp.Bytecode().Instructions)
		result := vm.LastPoppedStackElem()

		if result.Type != value.TYPE_ARRAY {
			t.Fatalf("expected array for %q, got %s", tt.input, result.Type)
		}
		arr := result.AsArray()
		if len(arr) != len(tt.expected) {
			t.Fatalf("expected %d elements for %q, got %d", len(tt.expected), tt.input, len(arr))
		}
		for i, expected := range tt.expected {
			if arr[i].AsInt() != expected {
				t.Errorf("expected %d at index %d for %q, got %d", expected, i, tt.input, arr[i].AsInt())
			}
		}
	}
}

// Test map function
func TestBuiltinMap(t *testing.T) {
	tests := []struct {
		input    string
		expected []int64
	}{
		// Basic map with lambda - argument order: map(arr, fn)
		{`map([1, 2, 3], x => x * 2);`, []int64{2, 4, 6}},
		// Map with named function
		{`func double(x) = x * 2; map([1, 2, 3], double);`, []int64{2, 4, 6}},
		// Empty array
		{`map([], x => x * 2);`, []int64{}},
		// Map with addition
		{`map([10, 20, 30], x => x + 5);`, []int64{15, 25, 35}},
	}

	for _, tt := range tests {
		program := parse(tt.input)
		comp := compiler.New()
		err := comp.Compile(program)
		if err != nil {
			t.Fatalf("compiler error for %q: %s", tt.input, err)
		}

		vm := New(comp.Constants())
		err = vm.Run(comp.Bytecode().Instructions)
		if err != nil {
			t.Fatalf("vm error for %q: %s", tt.input, err)
		}

		result := vm.LastPoppedStackElem()
		if result.Type != value.TYPE_ARRAY {
			t.Fatalf("expected array for %q, got %s", tt.input, result.Type)
		}
		arr := result.AsArray()
		if len(arr) != len(tt.expected) {
			t.Fatalf("expected %d elements for %q, got %d", len(tt.expected), tt.input, len(arr))
		}
		for i, expected := range tt.expected {
			if arr[i].AsInt() != expected {
				t.Errorf("expected %d at index %d for %q, got %d", expected, i, tt.input, arr[i].AsInt())
			}
		}
	}
}

// Test filter function
func TestBuiltinFilter(t *testing.T) {
	tests := []struct {
		input    string
		expected []int64
	}{
		// Filter even numbers - argument order: filter(arr, pred)
		{`func isEven(x) = x % 2 == 0; filter([1, 2, 3, 4, 5, 6], isEven);`, []int64{2, 4, 6}},
		// Filter with lambda
		{`filter([1, 2, 3, 4, 5], x => x > 2);`, []int64{3, 4, 5}},
		// Filter all elements
		{`filter([1, 2, 3], x => x > 0);`, []int64{1, 2, 3}},
		// Filter no elements
		{`filter([1, 2, 3], x => x > 10);`, []int64{}},
		// Empty array
		{`filter([], x => x > 0);`, []int64{}},
	}

	for _, tt := range tests {
		program := parse(tt.input)
		comp := compiler.New()
		err := comp.Compile(program)
		if err != nil {
			t.Fatalf("compiler error for %q: %s", tt.input, err)
		}

		vm := New(comp.Constants())
		err = vm.Run(comp.Bytecode().Instructions)
		if err != nil {
			t.Fatalf("vm error for %q: %s", tt.input, err)
		}

		result := vm.LastPoppedStackElem()
		if result.Type != value.TYPE_ARRAY {
			t.Fatalf("expected array for %q, got %s", tt.input, result.Type)
		}
		arr := result.AsArray()
		if len(arr) != len(tt.expected) {
			t.Fatalf("expected %d elements for %q, got %d", len(tt.expected), tt.input, len(arr))
		}
		for i, expected := range tt.expected {
			if arr[i].AsInt() != expected {
				t.Errorf("expected %d at index %d for %q, got %d", expected, i, tt.input, arr[i].AsInt())
			}
		}
	}
}

// Test reduce function
func TestBuiltinReduce(t *testing.T) {
	tests := []vmTestCase{
		// Sum of array - argument order: reduce(arr, fn, init)
		{`reduce([1, 2, 3, 4, 5], (acc, x) => acc + x, 0);`, int64(15)},
		// Product of array
		{`reduce([1, 2, 3, 4], (acc, x) => acc * x, 1);`, int64(24)},
		// Count elements
		{`reduce([1, 2, 3], (count, x) => count + 1, 0);`, int64(3)},
		// Empty array returns initial
		{`reduce([], (acc, x) => acc + x, 42);`, int64(42)},
		// String concatenation
		{`reduce(["a", "b", "c"], (acc, x) => concat(acc, x), "");`, "abc"},
	}

	runVmTests(t, tests)
}

// Test combining map/filter/reduce
func TestHigherOrderCombined(t *testing.T) {
	tests := []vmTestCase{
		// Sum of doubled even numbers - argument order: arr first
		{`
			arr = [1, 2, 3, 4, 5, 6];
			evens = filter(arr, x => x % 2 == 0);
			doubled = map(evens, x => x * 2);
			reduce(doubled, (a, b) => a + b, 0);
		`, int64(24)}, // (2+4+6) * 2 = 24
		// Pipeline style: x |> f(y) -> f(x, y)
		{`[1, 2, 3, 4] |> filter(x => x > 1) |> map(x => x * 10) |> reduce((a, b) => a + b, 0);`, int64(90)}, // (2+3+4) * 10 = 90
	}

	runVmTests(t, tests)
}

// Test module system
func TestModules(t *testing.T) {
	tests := []vmTestCase{
		// Use core.math module
		{`use core.math; math.abs(-5);`, int64(5)},
		{`use core.math; math.abs(3);`, int64(3)},
		{`use core.math; math.min(3, 7);`, int64(3)},
		{`use core.math; math.max(3, 7);`, int64(7)},
		// Combine module functions
		{`use core.math; math.abs(math.min(-10, -5));`, int64(10)},
	}

	runVmTests(t, tests)
}

// Test module member access
func TestModuleMemberAccess(t *testing.T) {
	tests := []vmTestCase{
		// Use math module with calculations
		{`
			use core.math;
			a = -10;
			b = math.abs(a);
			b + 5;
		`, int64(15)},
		// Chain module function calls
		{`
			use core.math;
			x = math.max(1, 2);
			y = math.max(x, 3);
			math.max(y, 4);
		`, int64(4)},
	}

	runVmTests(t, tests)
}

// Test core.io module (effect module)
func TestCoreIOModule(t *testing.T) {
	// Test that io module can be loaded and functions called
	// Note: print/println output to stdout, we just verify they don't error
	input := `
		use core.io;
		io.print("test");
		io.println("test");
		42;
	`

	program := parse(input)
	comp := compiler.New()
	err := comp.Compile(program)
	if err != nil {
		t.Fatalf("compiler error: %s", err)
	}

	vm := New(comp.Constants())
	err = vm.Run(comp.Bytecode().Instructions)
	if err != nil {
		t.Fatalf("vm error: %s", err)
	}

	result := vm.LastPoppedStackElem()
	if result.AsInt() != 42 {
		t.Errorf("expected 42, got %v", result)
	}
}

// Test core.io format function
func TestCoreIOFormat(t *testing.T) {
	tests := []vmTestCase{
		{`use core.io; io.format("Hello {}!", "World");`, "Hello World!"},
		{`use core.io; io.format("{} + {} = {}", 1, 2, 3);`, "1 + 2 = 3"},
		{`use core.io; io.format("No placeholders");`, "No placeholders"},
	}
	runVmTests(t, tests)
}

// Test core.math extended functions
func TestCoreMathExtended(t *testing.T) {
	tests := []vmTestCase{
		// floor/ceil/round
		{`use core.math; math.floor(3.7);`, int64(3)},
		{`use core.math; math.ceil(3.2);`, int64(4)},
		{`use core.math; math.round(3.5);`, int64(4)},
		{`use core.math; math.round(3.4);`, int64(3)},
		// sqrt
		{`use core.math; math.sqrt(16);`, 4.0},
		{`use core.math; math.sqrt(2);`, 1.4142135623730951},
		// pow
		{`use core.math; math.pow(2, 3);`, 8.0},
		{`use core.math; math.pow(3, 2);`, 9.0},
	}
	runVmTests(t, tests)
}

// Test core.string module
func TestCoreStringModule(t *testing.T) {
	tests := []vmTestCase{
		// split/join
		{`use core.string; string.split("a,b,c", ",");`, []interface{}{"a", "b", "c"}},
		{`use core.string; string.join(["a", "b", "c"], "-");`, "a-b-c"},
		// trim
		{`use core.string; string.trim("  hello  ");`, "hello"},
		// upper/lower
		{`use core.string; string.upper("hello");`, "HELLO"},
		{`use core.string; string.lower("HELLO");`, "hello"},
		// starts_with/ends_with/contains
		{`use core.string; string.starts_with("hello", "he");`, true},
		{`use core.string; string.starts_with("hello", "lo");`, false},
		{`use core.string; string.ends_with("hello", "lo");`, true},
		{`use core.string; string.ends_with("hello", "he");`, false},
		{`use core.string; string.contains("hello", "ell");`, true},
		{`use core.string; string.contains("hello", "xyz");`, false},
		// replace
		{`use core.string; string.replace("hello world", "world", "calcium");`, "hello calcium"},
		// substring
		{`use core.string; string.substring("hello", 1, 4);`, "ell"},
		{`use core.string; string.substring_from("hello", 2);`, "llo"},
		// char_at
		{`use core.string; match string.char_at("hello", 0) Maybe.Some(c) => c Maybe.None => "";`, "h"},
		{`use core.string; match string.char_at("hello", 4) Maybe.Some(c) => c Maybe.None => "";`, "o"},
		{`use core.string; match string.char_at("hello", 9) Maybe.Some(c) => false Maybe.None => true;`, true},
		// index_of
		{`use core.string; string.index_of("hello", "l");`, int64(2)},
		{`use core.string; string.index_of("hello", "x");`, int64(-1)},
	}
	runVmTests(t, tests)
}

// Test core.array module
func TestCoreArrayModule(t *testing.T) {
	tests := []vmTestCase{
		// reverse
		{`use core.array; array.reverse([1, 2, 3]);`, []interface{}{int64(3), int64(2), int64(1)}},
		// slice
		{`use core.array; array.slice([1, 2, 3, 4, 5], 1, 4);`, []interface{}{int64(2), int64(3), int64(4)}},
		{`use core.array; array.slice_from([1, 2, 3], 1);`, []interface{}{int64(2), int64(3)}},
		// index_of
		{`use core.array; array.index_of([1, 2, 3], 2);`, int64(1)},
		{`use core.array; array.index_of([1, 2, 3], 5);`, int64(-1)},
		// flatten
		{`use core.array; array.flatten([[1, 2], [3, 4]]);`, []interface{}{int64(1), int64(2), int64(3), int64(4)}},
		{`use core.array; array.flatten([1, [2, 3], 4]);`, []interface{}{int64(1), int64(2), int64(3), int64(4)}},
		// unique
		{`use core.array; array.unique([1, 2, 2, 3, 1]);`, []interface{}{int64(1), int64(2), int64(3)}},
		// zip
		{`use core.array; array.zip([1, 2], ["a", "b"]);`, []interface{}{
			[]interface{}{int64(1), "a"},
			[]interface{}{int64(2), "b"},
		}},
		// take/drop
		{`use core.array; array.take([1, 2, 3, 4, 5], 3);`, []interface{}{int64(1), int64(2), int64(3)}},
		{`use core.array; array.drop([1, 2, 3, 4, 5], 2);`, []interface{}{int64(3), int64(4), int64(5)}},
		// sum/product
		{`use core.array; array.sum([1, 2, 3, 4, 5]);`, int64(15)},
		{`use core.array; array.product([1, 2, 3, 4]);`, int64(24)},
	}
	runVmTests(t, tests)
}

// Test core.json module
func TestCoreJSONModule(t *testing.T) {
	tests := []vmTestCase{
		// Parse integers
		{`use core.json; json.parse("42") !? { success(v) => v failure(e) => 0 };`, int64(42)},
		{`use core.json; json.parse("-17") !? { success(v) => v failure(e) => 0 };`, int64(-17)},
		// Parse float
		{`use core.json; json.parse("3.14") !? { success(v) => v failure(e) => 0.0 };`, 3.14},
		// Parse booleans
		{`use core.json; json.parse("true") !? { success(v) => v failure(e) => false };`, true},
		{`use core.json; json.parse("false") !? { success(v) => v failure(e) => true };`, false},
		// Parse strings
		{`use core.json; json.parse('"hello"') !? { success(v) => v failure(e) => "" };`, "hello"},
		// Parse arrays
		{`use core.json; json.parse("[1, 2, 3]") !? { success(v) => v[0] failure(e) => 0 };`, int64(1)},
		{`use core.json; json.parse("[1, 2, 3]") !? { success(v) => len(v) failure(e) => 0 };`, int64(3)},
		// Parse objects
		{`use core.json; json.parse('{"name": "Alice"}') !? { success(v) => v["name"] failure(e) => "" };`, "Alice"},
		// Stringify
		{`use core.json; json.stringify(42) !? { success(v) => v failure(e) => "" };`, "42"},
		{`use core.json; json.stringify(true) !? { success(v) => v failure(e) => "" };`, "true"},
		{`use core.json; json.stringify("hello") !? { success(v) => v failure(e) => "" };`, `"hello"`},
		{`use core.json; json.stringify([1, 2, 3]) !? { success(v) => v failure(e) => "" };`, "[1,2,3]"},
		// Round-trip
		{`use core.json; json.parse(json.stringify(42) !? { success(v) => v failure(_) => "" }) !? { success(v) => v failure(_) => 0 };`, int64(42)},
		// Aliases
		{`use core.json; json.decode("42") !? { success(v) => v failure(e) => 0 };`, int64(42)},
		{`use core.json; json.encode(42) !? { success(v) => v failure(e) => "" };`, "42"},
		// Error case
		{`use core.json; json.parse("invalid") !? { success(v) => "ok" failure(e) => "error" };`, "error"},
	}
	runVmTests(t, tests)
}

func TestHashLiterals(t *testing.T) {
	tests := []vmTestCase{
		// Empty hash
		{`len({});`, int64(0)},
		// Hash literal
		{`h = {name: "Alice", age: 30}; len(h);`, int64(2)},
		// Dot access
		{`h = {name: "Alice", age: 30}; h.name;`, "Alice"},
		{`h = {name: "Alice", age: 30}; h.age;`, int64(30)},
		// Bracket access
		{`h = {name: "Alice"}; h["name"];`, "Alice"},
		// Dynamic key
		{`h = {name: "Bob"}; k = "name"; h[k];`, "Bob"},
		// Missing keys are errors; use get(h, key) for Maybe.
		// String keys with spaces
		{`h = {"my key": 42}; h["my key"];`, int64(42)},
	}
	runVmTests(t, tests)
}

func TestHashBuiltins(t *testing.T) {
	tests := []vmTestCase{
		// keys
		{`keys({a: 1, b: 2, c: 3});`, []interface{}{"a", "b", "c"}},
		{`keys({});`, []interface{}{}},
		// values
		{`values({a: 1, b: 2, c: 3});`, []interface{}{int64(1), int64(2), int64(3)}},
		{`values({});`, []interface{}{}},
		// len
		{`len({a: 1, b: 2});`, int64(2)},
	}
	runVmTests(t, tests)
}

func TestNestedHash(t *testing.T) {
	tests := []vmTestCase{
		// Nested hash access
		{`h = {user: {name: "Alice"}}; h.user.name;`, "Alice"},
		{`h = {data: {items: [1, 2, 3]}}; h.data.items[1];`, int64(2)},
		// Hash with various value types
		{`h = {num: 42, str: "hello", flag: true, arr: [1, 2]}; h.num;`, int64(42)},
		{`h = {num: 42, str: "hello", flag: true, arr: [1, 2]}; h.str;`, "hello"},
		{`h = {num: 42, str: "hello", flag: true, arr: [1, 2]}; h.flag;`, true},
		{`h = {num: 42, str: "hello", flag: true, arr: [1, 2]}; h.arr[0];`, int64(1)},
	}
	runVmTests(t, tests)
}

func TestArrayDestructuring(t *testing.T) {
	tests := []vmTestCase{
		// Basic array destructuring
		{`[a, b, c] = [1, 2, 3]; a;`, int64(1)},
		{`[a, b, c] = [1, 2, 3]; b;`, int64(2)},
		{`[a, b, c] = [1, 2, 3]; c;`, int64(3)},
		// Single element
		{`[x] = [42]; x;`, int64(42)},
		// Two elements
		{`[x, y] = [10, 20]; x + y;`, int64(30)},
		// More elements in array (extras ignored)
		{`[a, b] = [1, 2, 3, 4]; a + b;`, int64(3)},
		// With expressions on right side
		{`arr = [100, 200]; [x, y] = arr; x;`, int64(100)},
	}
	runVmTests(t, tests)
}

func TestMissingAccessErrors(t *testing.T) {
	runVmErrorTests(t, []string{
		`h = {name: "Alice"}; h.missing;`,
		`h = {name: "Alice"}; h["missing"];`,
		`[a, b, c] = [1, 2];`,
		`t = (1, 2); t[5];`,
	})
}

func TestHeadTailDestructuring(t *testing.T) {
	tests := []vmTestCase{
		// Basic head|tail
		{`[h | t] = [1, 2, 3, 4]; h;`, int64(1)},
		{`[h | t] = [1, 2, 3, 4]; t;`, []interface{}{int64(2), int64(3), int64(4)}},
		// Single element array
		{`[h | t] = [42]; h;`, int64(42)},
		{`[h | t] = [42]; t;`, []interface{}{}},
		// Two elements
		{`[first | rest] = [10, 20]; first;`, int64(10)},
		{`[first | rest] = [10, 20]; rest;`, []interface{}{int64(20)}},
		// With variable
		{`arr = [5, 10, 15]; [x | xs] = arr; x;`, int64(5)},
	}
	runVmTests(t, tests)
}

func TestRegexLiteral(t *testing.T) {
	tests := []vmTestCase{
		// Basic regex literals compile without error
		{`/hello/; true;`, true},
		{`/^[a-z]+$/; true;`, true},
		{`/\d{3}-\d{4}/; true;`, true},
	}
	runVmTests(t, tests)
}

func TestRegexMatches(t *testing.T) {
	tests := []vmTestCase{
		// Basic matches
		{`use core.regex; regex.matches("hello", /hello/);`, true},
		{`use core.regex; regex.matches("world", /hello/);`, false},
		{`use core.regex; regex.matches("HELLO", /hello/);`, false},
		{`use core.regex; regex.matches("HELLO", /hello/i);`, true},
		// Pattern matching
		{`use core.regex; regex.matches("123-4567", /^\d{3}-\d{4}$/);`, true},
		{`use core.regex; regex.matches("12-4567", /^\d{3}-\d{4}$/);`, false},
		{`use core.regex; regex.matches("abc", /^[a-z]+$/);`, true},
		{`use core.regex; regex.matches("ABC", /^[a-z]+$/);`, false},
		{`use core.regex; regex.matches("ABC", /^[a-z]+$/i);`, true},
		// Escape sequences
		{`use core.regex; regex.matches("https://", /https?:\/\//);`, true},
		{`use core.regex; regex.matches("http://", /https?:\/\//);`, true},
	}
	runVmTests(t, tests)
}

func TestRegexFindAll(t *testing.T) {
	tests := []vmTestCase{
		// find_all returns all matches
		{`use core.regex; regex.find_all("abc123def456", /\d+/);`, []interface{}{"123", "456"}},
		{`use core.regex; regex.find_all("no numbers here", /\d+/);`, []interface{}{}},
	}
	runVmTests(t, tests)
}

func TestRegexReplace(t *testing.T) {
	tests := []vmTestCase{
		// Basic replacement
		{`use core.regex; regex.replace("hello world", /world/, "universe");`, "hello universe"},
		{`use core.regex; regex.replace("a1b2c3", /\d/, "X");`, "aXbXcX"},
	}
	runVmTests(t, tests)
}

func TestRegexSplit(t *testing.T) {
	tests := []vmTestCase{
		// Split by pattern
		{`use core.regex; regex.split("a1b2c3", /\d/);`, []interface{}{"a", "b", "c", ""}},
		{`use core.regex; regex.split("one,two;three", /[,;]/);`, []interface{}{"one", "two", "three"}},
	}
	runVmTests(t, tests)
}

// Test parseGitHubURL helper function
func TestParseGitHubURL(t *testing.T) {
	tests := []struct {
		url    string
		author string
		repo   string
	}{
		{"github.com/ytnobody/json-calcium", "ytnobody", "json-calcium"},
		{"github.com/author/repo", "author", "repo"},
		{"https://github.com/user/project", "user", "project"},
		{"http://github.com/foo/bar", "foo", "bar"},
	}

	for _, tt := range tests {
		author, repo := parseGitHubURL(tt.url)
		if author != tt.author {
			t.Errorf("parseGitHubURL(%q) author = %q, want %q", tt.url, author, tt.author)
		}
		if repo != tt.repo {
			t.Errorf("parseGitHubURL(%q) repo = %q, want %q", tt.url, repo, tt.repo)
		}
	}
}

// Test cache directory path generation
func TestCachePaths(t *testing.T) {
	// Test getModuleCachePath
	path, err := getModuleCachePath("ytnobody", "json")
	if err != nil {
		t.Fatalf("getModuleCachePath returned error: %v", err)
	}
	if path == "" {
		t.Error("getModuleCachePath returned empty path")
	}

	// Should contain author and module name
	if !contains(path, "ytnobody") || !contains(path, "json") {
		t.Errorf("getModuleCachePath(%q, %q) = %q, should contain author and module", "ytnobody", "json", path)
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// Test exported cache functions for calcium cache command
func TestCacheExportedFunctions(t *testing.T) {
	// Test GetCacheDir
	cacheDir := GetCacheDir()
	if cacheDir == "" {
		t.Error("GetCacheDir returned empty string")
	}

	// Test ListCachedModules on empty/non-existent cache
	modules, err := ListCachedModules()
	if err != nil {
		t.Errorf("ListCachedModules returned error: %v", err)
	}
	// modules can be empty or contain items, both are valid
	_ = modules

	// Test GetCacheSize
	size, err := GetCacheSize()
	if err != nil {
		t.Errorf("GetCacheSize returned error: %v", err)
	}
	if size < 0 {
		t.Error("GetCacheSize returned negative size")
	}

	// Test IsModuleCached for non-existent module
	cached := IsModuleCached("nonexistent", "module")
	// Should return false for non-existent module
	_ = cached // Result depends on cache state
}

// Test CachedModule struct
func TestTailCallOptimization(t *testing.T) {
	tests := []vmTestCase{
		// Simple tail-recursive function (countdown) using match
		{
			input: `
				func countDown(n) =
					match n
						0 => 0
						_ => countDown(n - 1);
				countDown(10);
			`,
			expected: 0,
		},
		// Tail-recursive sum with accumulator
		{
			input: `
				func sum(n, acc) =
					match n
						0 => acc
						_ => sum(n - 1, acc + n);
				sum(100, 0);
			`,
			expected: 5050,
		},
		// Non-tail call should still work (result is used in expression)
		{
			input: `
				func factorial(n) =
					match n
						0 => 1
						_ => n * factorial(n - 1);
				factorial(10);
			`,
			expected: 3628800,
		},
		// Tail-recursive factorial with accumulator
		{
			input: `
				func fact(n, acc) =
					match n
						0 => acc
						_ => fact(n - 1, n * acc);
				fact(10, 1);
			`,
			expected: 3628800,
		},
		// Simple function call (no recursion, ensure normal calls still work)
		{
			input:    "func add(a, b) = a + b; add(3, 7);",
			expected: 10,
		},
	}
	runVmTests(t, tests)
}

func TestTailCallDeepRecursion(t *testing.T) {
	// This test specifically verifies that TCO prevents stack overflow
	// by running a very deep recursion that would fail without it.
	program := parse(`
		func loop(n) =
			match n
				0 => 0
				_ => loop(n - 1);
		loop(100000);
	`)

	comp := compiler.New()
	err := comp.Compile(program)
	if err != nil {
		t.Fatalf("compiler error: %s", err)
	}

	vm := New(comp.Constants())
	err = vm.Run(comp.Bytecode().Instructions)
	if err != nil {
		t.Fatalf("vm error (stack overflow?): %s", err)
	}

	result := vm.LastPoppedStackElem()
	testExpectedValue(t, 0, result)
}

// A tail-recursive infinite loop never overflows the call stack (TCO reuses the
// frame) and never OOMs on its own, so without a step budget it just runs forever.
// RunOptions.MaxSteps must make it fail cleanly instead (issue #211).
func TestMaxStepsBudgetStopsTailRecursiveInfiniteLoop(t *testing.T) {
	program := parse(`
		func loop(n) = loop(n + 1);
		loop(0);
	`)

	comp := compiler.New()
	if err := comp.Compile(program); err != nil {
		t.Fatalf("compiler error: %s", err)
	}

	vm := New(comp.Constants())
	vm.SetRunOptions(&RunOptions{MaxSteps: 1000})
	err := vm.Run(comp.Bytecode().Instructions)
	if err == nil {
		t.Fatal("expected execution budget error, got nil")
	}
	if !strings.Contains(err.Error(), "execution budget exceeded") {
		t.Errorf("expected execution budget error, got: %s", err)
	}
}

// MaxSteps of 0 (the zero value) must behave exactly like not setting RunOptions
// at all, preserving existing unlimited behavior for callers that don't opt in.
func TestMaxStepsZeroMeansUnlimited(t *testing.T) {
	program := parse(`
		func loop(n) =
			match n
				0 => 0
				_ => loop(n - 1);
		loop(5000);
	`)

	comp := compiler.New()
	if err := comp.Compile(program); err != nil {
		t.Fatalf("compiler error: %s", err)
	}

	vm := New(comp.Constants())
	vm.SetRunOptions(&RunOptions{MaxSteps: 0})
	if err := vm.Run(comp.Bytecode().Instructions); err != nil {
		t.Fatalf("vm error with MaxSteps=0: %s", err)
	}
}

func TestNonTailRecursionReportsStackOverflow(t *testing.T) {
	// Non-tail recursion cannot be optimized away, so it must exhaust the frame
	// stack. Before the bounds check in pushFrame this indexed past the end of
	// the frame slice and crashed the whole process with a Go panic.
	program := parse(`
		func countdown(n) =
			match n
				0 => 0
				_ => 1 + countdown(n - 1);
		countdown(100000);
	`)

	comp := compiler.New()
	if err := comp.Compile(program); err != nil {
		t.Fatalf("compiler error: %s", err)
	}

	vm := New(comp.Constants())
	err := vm.Run(comp.Bytecode().Instructions)
	if err == nil {
		t.Fatal("expected a stack overflow error, got nil")
	}
	if !strings.Contains(err.Error(), "stack overflow") {
		t.Fatalf("expected a stack overflow error, got: %s", err)
	}
	if !strings.Contains(err.Error(), "call depth") {
		t.Fatalf("expected the call depth to be reported, got: %s", err)
	}
}

func TestStackOverflowTraceIsBounded(t *testing.T) {
	// A stack overflow happens at maximum depth, so rendering every frame would
	// produce thousands of lines. The trace must be truncated instead.
	program := parse(`
		func countdown(n) =
			match n
				0 => 0
				_ => 1 + countdown(n - 1);
		countdown(100000);
	`)

	comp := compiler.New()
	if err := comp.Compile(program); err != nil {
		t.Fatalf("compiler error: %s", err)
	}

	vm := New(comp.Constants())
	err := vm.Run(comp.Bytecode().Instructions)
	if err == nil {
		t.Fatal("expected a stack overflow error, got nil")
	}

	rendered := 0
	for _, line := range strings.Split(err.Error(), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "countdown at ") {
			rendered++
		}
	}
	if rendered == 0 {
		t.Fatal("expected the stack trace to contain call frames")
	}
	if rendered > maxStackTraceFrames {
		t.Fatalf("stack trace was not truncated: rendered %d frames (limit %d)", rendered, maxStackTraceFrames)
	}
	if !strings.Contains(err.Error(), "frame(s) omitted") {
		t.Fatalf("expected an omission marker in the stack trace, got: %s", err)
	}
}

func TestBitwiseOperators(t *testing.T) {
	// runVmExpr compiles without the optimizer, so these exercise the VM opcodes
	// rather than constant folding.
	tests := []struct {
		input    string
		expected int64
	}{
		{"12 & 10;", 8},
		{"12 | 10;", 14},
		{"12 ^ 10;", 6},
		{"1 << 4;", 16},
		{"256 >> 3;", 32},
		{"^0;", -1},
		{"^5;", -6},
		{"-1 >> 1;", -1}, // arithmetic shift keeps the sign
		{"5 >> 70;", 0},  // oversized shifts are defined, not a panic
		{"1 << 70;", 0},
		{"1 + 2 << 3;", 17}, // Go precedence: 1 + (2 << 3)
	}

	for _, tt := range tests {
		result := runVmExpr(t, tt.input)
		if result.Type != value.TYPE_INT || result.AsInt() != tt.expected {
			t.Errorf("%q: expected %d, got %v", tt.input, tt.expected, result)
		}
	}
}

func TestBitwiseOperandTypeErrors(t *testing.T) {
	runVmErrorTests(t, []string{
		`func f(x, y) = x & y; f(1, 2.0);`,
		`func f(x, y) = x | y; f("a", 1);`,
		`func f(x, y) = x << y; f(1, 2.0);`,
		`func f(x) = ^x; f(1.5);`,
	})
}

func TestNegativeShiftCountIsAnError(t *testing.T) {
	// A negative shift count would panic in Go, so it must be rejected first.
	program := parse(`func f(x, y) = x << y; f(1, 0 - 1);`)
	comp := compiler.New()
	if err := comp.Compile(program); err != nil {
		t.Fatalf("compiler error: %s", err)
	}

	vm := New(comp.Constants())
	err := vm.Run(comp.Bytecode().Instructions)
	if err == nil {
		t.Fatal("expected an error for a negative shift count, got nil")
	}
	if !strings.Contains(err.Error(), "shift count must be non-negative") {
		t.Fatalf("unexpected error: %s", err)
	}
}

func TestADTConstructorPatternLiteralPayloads(t *testing.T) {
	// A literal inside a constructor pattern must match the payload by value.
	// Regression: every field used to be parsed as a binding, so `Tag(5)`
	// matched any single-payload Tag and silently bound a variable named "5".
	tests := []struct {
		input    string
		expected string
	}{
		{
			`type T = Tag(v) | Other; s = Tag(5);
			 match s Tag(5) => "literal" Tag(n) => "bound" Other => "other";`,
			"literal",
		},
		{
			`type T = Tag(v) | Other; s = Tag(9);
			 match s Tag(5) => "literal" Tag(n) => "bound" Other => "other";`,
			"bound",
		},
		{
			`type T = Tag(v) | Other; s = Tag("a");
			 match s Tag("a") => "literal" Tag(n) => "bound" Other => "other";`,
			"literal",
		},
		{
			`type T = Tag(v) | Other; s = Tag("b");
			 match s Tag("a") => "literal" Tag(n) => "bound" Other => "other";`,
			"bound",
		},
		{
			`type T = Pair(a, b) | Other; s = Pair(1, 2);
			 match s Pair(1, 2) => "both" Pair(x, y) => "pair" Other => "other";`,
			"both",
		},
		{
			`type T = Pair(a, b) | Other; s = Pair(1, 3);
			 match s Pair(1, 2) => "both" Pair(x, y) => "pair" Other => "other";`,
			"pair",
		},
		{
			`type T = Tag(v) | Other; s = Tag(0 - 3);
			 match s Tag(-3) => "neg" Tag(n) => "bound" Other => "other";`,
			"neg",
		},
		{
			`type T = Tag(v) | Other; s = Tag(true);
			 match s Tag(false) => "f" Tag(_) => "wild" Other => "other";`,
			"wild",
		},
		{
			`type T = Tag(v) | Other; s = Other;
			 match s Tag(1) => "one" Other => "other";`,
			"other",
		},
	}

	for _, tt := range tests {
		result := runVmExpr(t, tt.input)
		if result.Type != value.TYPE_STRING || result.AsString() != tt.expected {
			t.Errorf("%q: expected %q, got %v", tt.input, tt.expected, result)
		}
	}
}

func TestMatchNoArmMatched(t *testing.T) {
	// Every arm is conditional, including the final one: if nothing matches, the
	// match raises a runtime error instead of silently running the last body.
	tests := []string{
		// standard pattern
		`match 5 0 => 0 99 => 99;`,
		// constructor pattern, final arm
		`type T = A(v) | B(v); t = A(1); match t B(n) => n;`,
		// constructor pattern with a literal payload in the final arm
		`type T = A(v) | B(v); t = B(2); match t A(1) => 1 B(9) => 9;`,
		// guard whose condition is false
		`func f(n) = match n x if x > 10 => x; f(3);`,
	}

	for _, input := range tests {
		program := parse(input)
		comp := compiler.New()
		if err := comp.Compile(program); err != nil {
			t.Fatalf("unexpected compile error for %q: %s", input, err)
		}
		machine := New(comp.Constants())
		err := machine.Run(comp.Bytecode().Instructions)
		if err == nil {
			t.Fatalf("expected a no-match error for %q", input)
		}
		if !strings.Contains(err.Error(), "no match arm matched") {
			t.Fatalf("%q: unexpected error: %s", input, err)
		}
	}
}

func TestMatchFinalArmStillMatches(t *testing.T) {
	// The final arm is only an error when nothing matches; a matching final arm
	// runs normally, including one with a literal payload.
	tests := []struct {
		input    string
		expected int64
	}{
		{`match 0 0 => 10 99 => 20;`, 10},
		{`match 99 0 => 10 99 => 20;`, 20},
		{`type T = A(v) | B(v); t = B(2); match t A(1) => 1 B(2) => 2;`, 2},
		{`type T = A(v) | B(v); t = B(2); match t A(n) => 1 B(n) => n;`, 2},
		{`func f(n) = match n x if x > 10 => 1 x if x >= 0 => 2; f(3);`, 2},
		{`match 5 0 => 10 _ => 20;`, 20},
	}

	for _, tt := range tests {
		result := runVmExpr(t, tt.input)
		if result.Type != value.TYPE_INT || result.AsInt() != tt.expected {
			t.Errorf("%q: expected %d, got %v", tt.input, tt.expected, result)
		}
	}
}

// countOpcodeInFunctions counts `want` across the bodies of every compiled function
// in the pool - a tail call lives inside a function record, not in main.
func countOpcodeInFunctions(comp *compiler.Compiler, want bytecode.OpCode) int {
	n := 0
	for _, k := range comp.Constants() {
		if k.Type != value.TYPE_FUNCTION {
			continue
		}
		fn, ok := k.Data.(*value.Function)
		if !ok {
			continue
		}
		for ip := 0; ip < len(fn.Body); {
			op := bytecode.OpCode(fn.Body[ip])
			def, err := bytecode.Lookup(op)
			if err != nil {
				break
			}
			if op == want {
				n++
			}
			_, width := bytecode.ReadOperands(def, fn.Body[ip+1:])
			ip += 1 + width
		}
	}
	return n
}

// The recursive call is in the *first* of two arms, so an arm's jump-to-end
// instruction follows it. The call is still in tail position - the jump only skips
// the remaining arms and a tail call never returns to run it - so it must be
// optimized, or the recursion grows the stack and hits the frame limit.
//
// Both the bytecode and the depth-100000 run are asserted: the bytecode check is
// what makes this a test of *this* shape, since a call in the final arm would be
// optimized by the general mechanism and pass the run alone.
func TestTailCallInNonFinalMatchArm(t *testing.T) {
	program := parse(`
		func loop(n, acc) = match n <= 0
			false => loop(n - 1, acc + 1)
			true => acc;
		loop(100000, 0);
	`)

	comp := compiler.New()
	if err := comp.Compile(program); err != nil {
		t.Fatalf("compiler error: %s", err)
	}
	if got := countOpcodeInFunctions(comp, bytecode.OpTailCall); got == 0 {
		t.Fatalf("no OpTailCall in the compiled function: the call in a non-final arm was not optimized")
	}

	vm := New(comp.Constants())
	if err := vm.Run(comp.Bytecode().Instructions); err != nil {
		t.Fatalf("vm error (tail call not optimized?): %s", err)
	}
	testExpectedValue(t, 100000, vm.LastPoppedStackElem())
}

// The same, with the match inside a `do` block in the first of two arms.
func TestTailCallInsideDoBlockInNonFinalMatchArm(t *testing.T) {
	program := parse(`
		func loop(n, acc) = do
			m = n - 1
			match m < 0
				false => loop(m, acc + 1)
				true => acc
		end;
		loop(100000, 0);
	`)

	comp := compiler.New()
	if err := comp.Compile(program); err != nil {
		t.Fatalf("compiler error: %s", err)
	}
	if got := countOpcodeInFunctions(comp, bytecode.OpTailCall); got == 0 {
		t.Fatalf("no OpTailCall in the compiled function: the call in a non-final arm was not optimized")
	}

	vm := New(comp.Constants())
	if err := vm.Run(comp.Bytecode().Instructions); err != nil {
		t.Fatalf("vm error (tail call not optimized?): %s", err)
	}
	testExpectedValue(t, 100000, vm.LastPoppedStackElem())
}

func TestCachedModuleStruct(t *testing.T) {
	mod := CachedModule{
		Author: "testauthor",
		Name:   "testmodule",
		Path:   "/path/to/module",
		Size:   1024,
	}

	if mod.Author != "testauthor" {
		t.Errorf("CachedModule.Author = %q, want %q", mod.Author, "testauthor")
	}
	if mod.Name != "testmodule" {
		t.Errorf("CachedModule.Name = %q, want %q", mod.Name, "testmodule")
	}
}

// Test core.os module - env functions
func TestCoreOSEnv(t *testing.T) {
	// Set a test env var beforehand so we can read it back
	t.Setenv("CALCIUM_TEST_VAR", "hello_calcium")

	tests := []vmTestCase{
		// env() returns success(value) when the variable exists; use !? to unwrap
		{`use core.os; os.env("CALCIUM_TEST_VAR") !? { success(v) => v failure(e) => "" };`, "hello_calcium"},
		// env() returns failure when the variable is not set
		{`use core.os; os.env("CALCIUM_NONEXISTENT_XYZ_12345") !? { success(v) => true failure(e) => false };`, false},
		// env_all() returns a hash containing the test variable
		{`use core.os; has(os.env_all(), "CALCIUM_TEST_VAR");`, true},
	}
	runVmTests(t, tests)
}

// Test core.os module - args()
func TestCoreOSArgs(t *testing.T) {
	// os.Args always has at least the program name
	input := `
		use core.os;
		len(os.args()) >= 1;
	`
	program := parse(input)
	comp := compiler.New()
	if err := comp.Compile(program); err != nil {
		t.Fatalf("compiler error: %s", err)
	}
	vm := New(comp.Constants())
	if err := vm.Run(comp.Bytecode().Instructions); err != nil {
		t.Fatalf("vm error: %s", err)
	}
	result := vm.LastPoppedStackElem()
	if !result.AsBool() {
		t.Errorf("expected args() to return array with at least 1 element")
	}
}

// TestDoExpression verifies do...end block execution
func TestDoExpression(t *testing.T) {
	tests := []vmTestCase{
		// Simple do block returning a literal
		{`do 42 end;`, 42},
		// do block returning a string
		{`do "hello" end;`, "hello"},
		// do block with let binding and final expression
		{`do x = 10; x + 5 end;`, 15},
		// do block with multiple let bindings
		{`do a = 3; b = 4; a + b end;`, 7},
		// do block as function body
		{`func f(n) = do x = n * 2; x + 1 end; f(5);`, 11},
		// nested do blocks
		{`do x = do 10 end; x * 2 end;`, 20},
		// do block with expression statement (side-effect style)
		{`do y = 7; y * y end;`, 49},
	}
	runVmTests(t, tests)
}

func TestTupleLiteral(t *testing.T) {
	tests := []vmTestCase{
		// Basic tuple creation
		{
			input:    `(1, 2, 3);`,
			expected: "(1, 2, 3)",
		},
		// Tuple with mixed types
		{
			input:    `(1, "hello", true);`,
			expected: "(1, hello, true)",
		},
		// Tuple index access
		{
			input:    `t = (10, 20, 30); t[0];`,
			expected: int64(10),
		},
		{
			input:    `t = (10, 20, 30); t[1];`,
			expected: int64(20),
		},
		{
			input:    `t = (10, 20, 30); t[2];`,
			expected: int64(30),
		},
		// Tuple out-of-bounds returns null
		// Tuple length
		{
			input:    `len((1, 2, 3));`,
			expected: int64(3),
		},
		// Nested tuple
		{
			input:    `t = ((1, 2), (3, 4)); t[0];`,
			expected: "(1, 2)",
		},
		// Tuple equality check
		{
			input:    `t = (1, 2); t == (1, 2);`,
			expected: "true",
		},
		// Tuple in function return
		{
			input:    `func pair(a, b) = (a, b); p = pair(10, 20); p[0];`,
			expected: int64(10),
		},
	}

	// Special handling: convert string-expected tests
	for _, tt := range tests {
		program := parse(tt.input)
		comp := compiler.New()
		err := comp.Compile(program)
		if err != nil {
			t.Fatalf("compiler error for %q: %s", tt.input, err)
		}

		machine := New(comp.Constants())
		err = machine.Run(comp.Bytecode().Instructions)
		if err != nil {
			t.Fatalf("vm error for %q: %s", tt.input, err)
		}

		stackElem := machine.LastPoppedStackElem()

		switch expected := tt.expected.(type) {
		case int64:
			if stackElem.Type != value.TYPE_INT || stackElem.AsInt() != expected {
				t.Errorf("for %q: expected %d, got %s", tt.input, expected, stackElem.String())
			}
		case string:
			actual := stackElem.String()
			if actual != expected {
				t.Errorf("for %q: expected %q, got %q", tt.input, expected, actual)
			}
		case nil:
			if stackElem.Type != value.TYPE_INVALID {
				t.Errorf("for %q: expected null, got %s", tt.input, stackElem.String())
			}
		default:
			t.Fatalf("unhandled expected type for %q", tt.input)
		}
	}
}

// TestCoreIOFSFunctions tests the filesystem functions added to core.io
func TestCoreIOFSFunctions(t *testing.T) {
	// Create a temporary directory for testing
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.txt")

	// Write a test file
	if err := os.WriteFile(testFile, []byte("hello"), 0644); err != nil {
		t.Fatalf("failed to create test file: %v", err)
	}

	// exists: file exists
	existsResult := runVmExpr(t, `use core.io; io.exists("`+testFile+`");`)
	if existsResult.Type != value.TYPE_BOOL || !existsResult.AsBool() {
		t.Errorf("exists: expected true for existing file, got %v", existsResult)
	}

	// exists: missing file returns false
	missingPath := filepath.Join(tmpDir, "no_such_file.txt")
	notExistsResult := runVmExpr(t, `use core.io; io.exists("`+missingPath+`");`)
	if notExistsResult.Type != value.TYPE_BOOL || notExistsResult.AsBool() {
		t.Errorf("exists: expected false for missing file, got %v", notExistsResult)
	}

	// list_dir: directory listing returns success with array
	listing := runVmExpr(t, `use core.io; io.list_dir("`+tmpDir+`");`)
	if !listing.IsSuccess() {
		t.Errorf("list_dir: expected success, got %v", listing)
	}

	// mkdir: create subdirectory
	subDir := filepath.Join(tmpDir, "newdir")
	mkdirResult := runVmExpr(t, `use core.io; io.mkdir("`+subDir+`");`)
	if !mkdirResult.IsSuccess() {
		t.Errorf("mkdir: expected success, got %v", mkdirResult)
	}
	if _, err := os.Stat(subDir); os.IsNotExist(err) {
		t.Errorf("mkdir: directory was not created at %s", subDir)
	}

	// file_info: returns metadata hash with correct fields
	infoResult := runVmExpr(t, `use core.io; io.file_info("`+testFile+`");`)
	if !infoResult.IsSuccess() {
		t.Errorf("file_info: expected success, got %v", infoResult)
	} else {
		h := infoResult.AsSuccess().AsHash()
		name, ok := h.Get(value.String("name"))
		if !ok || name.AsString() != "test.txt" {
			t.Errorf("file_info: expected name=test.txt, got %v", name)
		}
		isDir, ok := h.Get(value.String("is_dir"))
		if !ok || isDir.AsBool() {
			t.Errorf("file_info: expected is_dir=false")
		}
		_, ok = h.Get(value.String("size"))
		if !ok {
			t.Errorf("file_info: expected size key in result")
		}
		_, ok = h.Get(value.String("modified"))
		if !ok {
			t.Errorf("file_info: expected modified key in result")
		}
	}

	// delete_file: remove existing file
	deleteResult := runVmExpr(t, `use core.io; io.delete_file("`+testFile+`");`)
	if !deleteResult.IsSuccess() {
		t.Errorf("delete_file: expected success, got %v", deleteResult)
	}
	if _, err := os.Stat(testFile); !os.IsNotExist(err) {
		t.Errorf("delete_file: file still exists after delete")
	}

	// delete_file: returns failure for nonexistent file
	deleteFailResult := runVmExpr(t, `use core.io; io.delete_file("`+testFile+`");`)
	if !deleteFailResult.IsFailure() {
		t.Errorf("delete_file: expected failure for nonexistent file, got %v", deleteFailResult)
	}
}

// runVmExpr runs a Calcium expression and returns the last stack element
func runVmExpr(t *testing.T, input string) value.Value {
	t.Helper()
	program := parse(input)
	comp := compiler.New()
	if err := comp.Compile(program); err != nil {
		t.Fatalf("compiler error: %s", err)
	}
	machine := New(comp.Constants())
	if err := machine.Run(comp.Bytecode().Instructions); err != nil {
		t.Fatalf("vm error: %s", err)
	}
	return machine.LastPoppedStackElem()
}

func TestSecretValues(t *testing.T) {
	tests := []vmTestCase{
		{input: `to_string(Secret.wrap("token"));`, expected: "<secret>"},
		{input: `to_string([Secret.wrap("token"), "public"]);`, expected: "[<secret>, public]"},
		{input: `to_string({auth: Secret.wrap("token")});`, expected: "{auth: <secret>}"},
		{input: `to_string(Secret.map(Secret.wrap("token"), s => concat("x-", s)));`, expected: "<secret>"},
		{input: `func! id(x) = x; cap = Secret.capability(id, {}); to_string(Secret.with(cap) { Secret.wrap("token") !!!> id });`, expected: "success(<secret>)"},
	}
	runVmTests(t, tests)
}

func TestSecretCapabilityMismatch(t *testing.T) {
	runVmErrorTests(t, []string{
		`func! send(x) = x; func! other(x) = x; cap = Secret.capability(other, {}); s = Secret.wrap("token"); Secret.with(cap) { s !!!> send };`,
	})
}

func TestSecretRuntimeBoundaryBackstop(t *testing.T) {
	// hide() is pure and its return type is not statically tracked as Secret,
	// so the compiler cannot reject the effect call; the VM must.
	runVmErrorTests(t, []string{
		`func! leak(x) = x; func hide(s) = s; hidden = hide(Secret.wrap("x")); leak(hidden);`,
		`use core.io!; Secret.map(Secret.wrap("SECRET"), x => io.println(x));`,
		`use core.io!; Secret.map(Secret.wrap("TOP-SECRET"), x => map([x], io.println));`,
		`use core.io!; Secret.map(Secret.wrap("TOP-SECRET"), x => reduce([1], (a, b) => io.println(x), 0));`,
	})
}

func TestSecretPolicyFromEnv(t *testing.T) {
	t.Setenv("CALCIUM_SECRET_WRITE_ALLOW", "entry, ./lib/auth.ca")
	vm := New(nil)
	if !vm.secretWriteAllowed["entry"] {
		t.Error("expected entry to be allowed from environment")
	}
	if !vm.secretWriteAllowed["./lib/auth.ca"] {
		t.Error("expected ./lib/auth.ca to be allowed from environment")
	}
}

func TestSecretModuleAllowlistRelativePath(t *testing.T) {
	vm := New(nil)
	vm.sourcePath = "/project/main.ca"
	vm.SetSecretWritePolicy([]string{"./lib/auth.ca"})
	if !vm.isModuleAllowed("/project/lib/auth.ca") {
		t.Error("expected project-relative module to be allowed")
	}
	if vm.isModuleAllowed("/other/lib/auth.ca") {
		t.Error("suffix path outside the project root must not be allowed")
	}

	// Module VMs store a directory in sourcePath; projectRoot must remain the
	// entry directory rather than being dirname'd a second time.
	moduleVM := New(nil)
	moduleVM.sourcePath = "/project/lib"
	moduleVM.projectRoot = "/project"
	moduleVM.SetSecretWritePolicy([]string{"./lib/auth.ca"})
	if !moduleVM.isModuleAllowed("/project/lib/auth.ca") {
		t.Error("expected module VM relative allowlist to use projectRoot")
	}
}

func TestSecretPolicyFromRunOptions(t *testing.T) {
	vm := New(nil)
	opts := DefaultRunOptions()
	opts.SecretWriteAllowed = []string{"entry"}
	vm.SetRunOptions(opts)
	if !vm.secretWriteAllowed["entry"] {
		t.Error("expected entry to be allowed from RunOptions")
	}
}

func TestSecretRuntimePolicyDefaultDeny(t *testing.T) {
	input := `func! send(x) = x; cap = Secret.capability(send, {}); Secret.with(cap) { Secret.wrap("token") !!!> send };`
	program := parse(input)
	comp := compiler.New()
	if err := comp.Compile(program); err != nil {
		t.Fatalf("compile error: %s", err)
	}
	vm := New(comp.Constants())
	if err := vm.Run(comp.Bytecode().Instructions); err == nil {
		t.Fatal("expected runtime error under default-deny secret policy")
	}
}

func TestBuiltinMaybe(t *testing.T) {
	tests := []vmTestCase{
		{input: `match Maybe.Some(42) Maybe.Some(v) => v Maybe.None => 0;`, expected: int64(42)},
		{input: `match Maybe.None Maybe.Some(v) => v Maybe.None => 0;`, expected: int64(0)},
		{input: `Maybe.Some(1) == Maybe.Some(1);`, expected: true},
		{input: `Maybe.None == Maybe.None;`, expected: true},
		{input: `Maybe.Some(1) == Maybe.None;`, expected: false},
		{input: `match ([1, 2, 3] |> map(Maybe.Some))[0] Maybe.Some(v) => v Maybe.None => 0;`, expected: int64(1)},
		{input: `func unwrap_or(m, d) = match m Maybe.Some(v) => v Maybe.None => d; unwrap_or(Maybe.None, 7);`, expected: int64(7)},
	}
	runVmTests(t, tests)
}

func TestADT(t *testing.T) {
	tests := []vmTestCase{
		// Zero-arity constructor
		{
			input:    `type Maybe = Some(value) | None; None;`,
			expected: "None",
		},
		// Single-arity constructor
		{
			input:    `type Maybe = Some(value) | None; Some(42);`,
			expected: "Some(42)",
		},
		// Pattern match on ADT - match first case
		{
			input:    `type Maybe = Some(value) | None; x = Some(10); match x Some(v) => v _ => 0;`,
			expected: int64(10),
		},
		// Pattern match on ADT - match second case (None)
		{
			input:    `type Maybe = Some(value) | None; x = None; match x Some(v) => v _ => 0;`,
			expected: int64(0),
		},
		// ADT equality
		{
			input:    `type Maybe = Some(value) | None; Some(1) == Some(1);`,
			expected: "true",
		},
		{
			input:    `type Maybe = Some(value) | None; Some(1) == Some(2);`,
			expected: "false",
		},
		{
			input:    `type Maybe = Some(value) | None; None == None;`,
			expected: "true",
		},
		// Multi-field constructor
		{
			input:    `type Pair = MkPair(a, b); p = MkPair(1, 2); match p MkPair(x, y) => x + y _ => 0;`,
			expected: int64(3),
		},
		// Recursive ADT (Tree)
		{
			input: `type Tree = Leaf(v) | Node(l, r);
				func sum_tree(t) = match t
					Leaf(v) => v
					Node(l, r) => sum_tree(l) + sum_tree(r);
				sum_tree(Node(Leaf(1), Node(Leaf(2), Leaf(3))));`,
			expected: int64(6),
		},
		// Index access on ADT values
		{
			input:    `type Maybe = Some(value) | None; x = Some(42); x[0];`,
			expected: int64(42),
		},
	}

	for _, tt := range tests {
		program := parse(tt.input)
		comp := compiler.New()
		err := comp.Compile(program)
		if err != nil {
			t.Fatalf("compiler error for %q: %s", tt.input, err)
		}

		machine := New(comp.Constants())
		err = machine.Run(comp.Bytecode().Instructions)
		if err != nil {
			t.Fatalf("vm error for %q: %s", tt.input, err)
		}

		stackElem := machine.LastPoppedStackElem()

		switch expected := tt.expected.(type) {
		case int64:
			if stackElem.Type != value.TYPE_INT || stackElem.AsInt() != expected {
				t.Errorf("for %q: expected %d, got %s", tt.input, expected, stackElem.String())
			}
		case string:
			actual := stackElem.String()
			if actual != expected {
				t.Errorf("for %q: expected %q, got %q", tt.input, expected, actual)
			}
		case nil:
			if stackElem.Type != value.TYPE_INVALID {
				t.Errorf("for %q: expected null, got %s", tt.input, stackElem.String())
			}
		default:
			t.Fatalf("unhandled expected type for %q", tt.input)
		}
	}
}

func TestEditDistance(t *testing.T) {
	tests := []struct {
		a, b     string
		expected int
	}{
		{"", "", 0},
		{"abc", "", 3},
		{"", "abc", 3},
		{"abc", "abc", 0},
		{"abc", "abd", 1},
		{"kitten", "sitting", 3},
		{"tostring", "toString", 1},
		{"length", "lngeth", 2},
	}

	for _, tt := range tests {
		got := editDistance(tt.a, tt.b)
		if got != tt.expected {
			t.Errorf("editDistance(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.expected)
		}
	}
}

func TestSuggestSimilarName(t *testing.T) {
	candidates := []string{"length", "push", "pop", "map", "filter"}

	t.Run("close typo suggested", func(t *testing.T) {
		result := suggestSimilarName("lnegth", candidates)
		if result == "" {
			t.Error("expected suggestion for close typo 'lnegth' -> 'length'")
		}
	})

	t.Run("very different name not suggested", func(t *testing.T) {
		result := suggestSimilarName("xyz123", candidates)
		if result != "" {
			t.Errorf("expected no suggestion for very different name, got: %s", result)
		}
	})

	t.Run("suggestion format contains did you mean", func(t *testing.T) {
		result := suggestSimilarName("lengt", candidates)
		if result != "" && !strings.Contains(result, "did you mean") {
			t.Errorf("unexpected suggestion format: %s", result)
		}
	})
}

func TestErrorMessageQuality(t *testing.T) {
	t.Run("array index type error has hint", func(t *testing.T) {
		input := `arr = [1, 2, 3]; arr["bad"];`
		_, err := testEvalVM(t, input)
		if err == nil {
			t.Fatal("expected runtime error, got none")
		}
		errMsg := err.Error()
		if !strings.Contains(errMsg, "integer") {
			t.Errorf("expected 'integer' in error message, got: %s", errMsg)
		}
	})

	t.Run("spread type error has hint", func(t *testing.T) {
		input := `f = (x) => x; f(42...);`
		_, err := testEvalVM(t, input)
		if err == nil {
			t.Fatal("expected runtime error, got none")
		}
		errMsg := err.Error()
		if !strings.Contains(errMsg, "array") {
			t.Errorf("expected 'array' in error message, got: %s", errMsg)
		}
	})
}

// testEvalVM compiles and runs the input, returning (result, error)
func testEvalVM(t *testing.T, input string) (string, error) {
	t.Helper()

	program := parse(input)

	comp := compiler.New()
	if err := comp.Compile(program); err != nil {
		return "", fmt.Errorf("compile error: %v", err)
	}

	machine := New(comp.Constants())
	if err := machine.Run(comp.Bytecode().Instructions); err != nil {
		return "", err
	}

	return machine.LastPoppedStackElem().String(), nil
}

// =============================================================================
// Function overloading tests
// =============================================================================

func TestFunctionOverloadByArity(t *testing.T) {
	tests := []vmTestCase{
		{
			// Two overloads differing by arity; call the 1-arg variant
			input: `
func greet(name) = "Hello, " + name;
func greet(first, last) = "Hello, " + first + " " + last;
greet("World");
`,
			expected: "Hello, World",
		},
		{
			// Call the 2-arg variant
			input: `
func greet(name) = "Hello, " + name;
func greet(first, last) = "Hello, " + first + " " + last;
greet("John", "Doe");
`,
			expected: "Hello, John Doe",
		},
		{
			// Three overloads - call the 0-arg variant
			input: `
func describe() = "no args";
func describe(a) = "one arg: " + a;
func describe(a, b) = "two args: " + a + ", " + b;
describe();
`,
			expected: "no args",
		},
		{
			// Three overloads - call the 1-arg variant
			input: `
func describe() = "no args";
func describe(a) = "one arg: " + a;
func describe(a, b) = "two args: " + a + ", " + b;
describe("x");
`,
			expected: "one arg: x",
		},
		{
			// Three overloads - call the 2-arg variant
			input: `
func describe() = "no args";
func describe(a) = "one arg: " + a;
func describe(a, b) = "two args: " + a + ", " + b;
describe("x", "y");
`,
			expected: "two args: x, y",
		},
		{
			// Arithmetic overloads
			input: `
func add(a) = a + 10;
func add(a, b) = a + b;
add(5);
`,
			expected: 15,
		},
		{
			// Arithmetic overloads - 2-arg variant
			input: `
func add(a) = a + 10;
func add(a, b) = a + b;
add(3, 4);
`,
			expected: 7,
		},
	}
	runVmTests(t, tests)
}

func TestFunctionOverloadErrorOnNoMatchingArity(t *testing.T) {
	input := `
func greet(name) = "Hello, " + name;
func greet(first, last) = "Hello, " + first + " " + last;
greet("a", "b", "c");
`
	program := parse(input)
	comp := compiler.New()
	if err := comp.Compile(program); err != nil {
		t.Fatalf("compiler error: %s", err)
	}
	machine := New(comp.Constants())
	err := machine.Run(comp.Bytecode().Instructions)
	if err == nil {
		t.Fatal("expected error for unmatched arity overload, got nil")
	}
}

func TestADTQualifiedConstructorPattern(t *testing.T) {
	// A pattern may name the variant alone or qualify it with its type. Values
	// store the short tag, so a qualified pattern has to be compared against
	// "TypeName.Tag" as well; without that, matching a variant from another
	// module (where only the type-qualified spelling is meaningful) never
	// matched anything.
	tests := []struct {
		input    string
		expected string
	}{
		{`type Shape = Circle(r) | Other; s = Circle(2);
		  match s Shape.Circle(r) => "qualified" Other => "other" _ => "none";`, "qualified"},
		{`type Shape = Circle(r) | Other; s = Circle(2);
		  match s Circle(r) => "short" Other => "other" _ => "none";`, "short"},
		{`type Shape = Circle(r) | Other; s = Other;
		  match s Shape.Circle(r) => "qualified" Other => "other" _ => "none";`, "other"},
		// The later declaration wins the constructor name, so the value is a B.
		{`type A = Same(x) | Other; type B = Same(y) | Other; v = Same(1);
		  match v A.Same(x) => "a" B.Same(y) => "b" _ => "none";`, "b"},
	}

	for _, tt := range tests {
		result := runVmExpr(t, tt.input)
		if result.Type != value.TYPE_STRING || result.AsString() != tt.expected {
			t.Errorf("%q: expected %q, got %v", tt.input, tt.expected, result)
		}
	}
}

func TestMatchInsideCallOrGroup(t *testing.T) {
	// A closing delimiter or a comma cannot start a case, so a match can be used
	// inside a call, an array or a group without a trailing ';'.
	tests := []struct {
		input    string
		expected int64
	}{
		{`func id(x) = x; id(match 1 1 => 7 _ => 0);`, 7},
		{`(match 2 1 => 7 2 => 8 _ => 0);`, 8},
		{`h = [match 1 1 => 7 _ => 0, match 2 2 => 9 _ => 0]; h[1];`, 9},
		{`{k: match 3 3 => 5 _ => 0}.k;`, 5},
		{`func two(a, b) = a + b; two(match 1 1 => 3 _ => 0, match 1 1 => 4 _ => 0);`, 7},
	}

	for _, tt := range tests {
		result := runVmExpr(t, tt.input)
		if result.Type != value.TYPE_INT || result.AsInt() != tt.expected {
			t.Errorf("%q: expected %d, got %v", tt.input, tt.expected, result)
		}
	}
}

// A call that cannot start because the frame stack is full must leave the VM as it
// found it. The closure and its arguments are pushed before the frame is created, so
// a failure that does not unwind leaves vm.sp permanently elevated and every later
// push and pop addresses the wrong slot - a corrupted VM instead of a clean error.
func TestCallClosureSyncRestoresStackOnDepthLimit(t *testing.T) {
	fn := &value.Function{
		Name:       "f",
		Parameters: []string{"x"},
		NumLocals:  1,
		Body:       []byte{byte(bytecode.OpReturn)},
	}
	cl := &value.Closure{Fn: fn}

	vm := New(nil)
	vm.framesIndex = MaxFrames
	spBefore, framesBefore := vm.sp, vm.framesIndex

	if _, err := vm.callClosureSync(cl, []value.Value{value.Int(1)}); err == nil {
		t.Fatal("expected a call-depth error")
	}
	if vm.sp != spBefore {
		t.Errorf("stack pointer not restored: before=%d after=%d", spBefore, vm.sp)
	}
	if vm.framesIndex != framesBefore {
		t.Errorf("frame index not restored: before=%d after=%d", framesBefore, vm.framesIndex)
	}
}

// A function whose NumLocals would push the stack pointer past StackSize must
// be rejected with a clean error at call time (issue #212), not left to panic
// (caught only by callClosureSync's recover()) when locals are later addressed
// out of range. Deserialize already rejects an oversized NumLocals, but this is
// the last line of defense for any value that reaches callClosure another way.
func TestCallClosureRejectsNumLocalsExceedingStackSize(t *testing.T) {
	fn := &value.Function{
		Name:       "f",
		Parameters: []string{"x"},
		NumLocals:  StackSize + 1,
		Body:       []byte{byte(bytecode.OpReturn)},
	}
	cl := &value.Closure{Fn: fn}

	vm := New(nil)
	if err := vm.push(value.Int(1)); err != nil {
		t.Fatalf("push: %v", err)
	}
	spBefore, framesBefore := vm.sp, vm.framesIndex

	if err := vm.callClosure(cl, 1); err == nil {
		t.Fatal("expected a stack overflow error, got nil")
	}
	if vm.sp != spBefore {
		t.Errorf("stack pointer not left unchanged: before=%d after=%d", spBefore, vm.sp)
	}
	if vm.framesIndex != framesBefore {
		t.Errorf("frame index not left unchanged: before=%d after=%d", framesBefore, vm.framesIndex)
	}
}

// isBitwiseOp relies on the bitwise opcodes forming one contiguous block, so an opcode
// inserted in the middle would silently change the classification. This pins the block,
// including the unary NOT that lives inside it.
func TestBitwiseOpcodesAreAContiguousBlock(t *testing.T) {
	want := []bytecode.OpCode{
		bytecode.OpBitAnd, bytecode.OpBitOr, bytecode.OpBitXor, bytecode.OpBitNot,
		bytecode.OpShl, bytecode.OpShr,
	}
	for i, op := range want {
		if got := int(op); got != int(bytecode.OpBitAnd)+i {
			t.Fatalf("opcode %d is not contiguous with OpBitAnd (%d)", got, bytecode.OpBitAnd)
		}
		if i == 3 {
			continue // OpBitNot is unary: inside the range, never a binary op
		}
		if !isBitwiseOp(op) {
			t.Errorf("isBitwiseOp(%d) = false, want true", op)
		}
	}
	// OpBitNot sits inside the range and is a unary operator: it must not reach the
	// binary path, which is guaranteed because it is never dispatched to executeBinaryOp.
	for _, op := range []bytecode.OpCode{bytecode.OpAdd, bytecode.OpSub, bytecode.OpMul, bytecode.OpDiv} {
		if isBitwiseOp(op) {
			t.Errorf("isBitwiseOp(%d) = true for an arithmetic opcode", op)
		}
	}
}

// A pattern's fields are bound only after every literal field has matched. Binding
// `x` first meant a rejected arm still assigned it: `Pair(x, 5)` against `Pair(10, 7)`
// left x = 10 for whatever came next.
func TestRejectedMatchArmDoesNotBindPatternFields(t *testing.T) {
	program := parse(`
		type Pair = Pair(a, b);
		p = Pair(10, 7);
		match p
			Pair(x, 5) => 0
			_ => 0;
		x;
	`)

	comp := compiler.New()
	if err := comp.Compile(program); err != nil {
		t.Fatalf("compiler error: %s", err)
	}
	vm := New(comp.Constants())
	if err := vm.Run(comp.Bytecode().Instructions); err != nil {
		t.Fatalf("vm error: %s", err)
	}

	got := vm.LastPoppedStackElem()
	if got.Type == value.TYPE_INT && got.AsInt() == 10 {
		t.Fatalf("the rejected arm bound x to 10")
	}
}

// TestRunRecoversFromPanic is a regression test for issue #190: the main
// frame's closure has no free variables, so OpGetFree indexes a nil slice.
// bytecode.ValidateInstructions does not (and cannot, in general) bound-check
// free-variable indices, since they depend on the closure that creates the
// function at runtime. Run's recover() safety net must turn this panic into
// a returned error instead of crashing the process.
func TestRunRecoversFromPanic(t *testing.T) {
	ins := bytecode.Make(bytecode.OpGetFree, 0)

	vm := New(nil)
	err := vm.Run(ins)
	if err == nil {
		t.Fatal("expected Run to return an error for an out-of-range free-variable index, got nil")
	}
}
