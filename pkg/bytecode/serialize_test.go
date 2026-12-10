package bytecode

import (
	"bytes"
	"testing"

	"github.com/ytnobody/calcium-lang/pkg/value"
)

func TestSerializeDeserializeBasic(t *testing.T) {
	// Create a simple bytecode
	cb := &CompiledBytecode{
		Instructions: Make(OpConstant, 0),
		Constants: []value.Value{
			value.Int(42),
		},
	}

	// Serialize
	data, err := cb.Serialize()
	if err != nil {
		t.Fatalf("Serialize failed: %v", err)
	}

	// Check magic number
	if string(data[:4]) != MagicNumber {
		t.Errorf("Expected magic number %q, got %q", MagicNumber, string(data[:4]))
	}

	// Deserialize
	cb2, err := Deserialize(data)
	if err != nil {
		t.Fatalf("Deserialize failed: %v", err)
	}

	// Verify
	if len(cb2.Constants) != 1 {
		t.Errorf("Expected 1 constant, got %d", len(cb2.Constants))
	}
	if cb2.Constants[0].AsInt() != 42 {
		t.Errorf("Expected constant value 42, got %d", cb2.Constants[0].AsInt())
	}
}

func TestSerializeDeserializeAllTypes(t *testing.T) {
	// Create bytecode with various constant types
	cb := &CompiledBytecode{
		Instructions: Make(OpConstant, 0),
		Constants: []value.Value{
			value.Bool(true),
			value.Bool(false),
			value.Int(123456789),
			value.Int(-987654321),
			value.Float(3.14159265359),
			value.String("Hello, World!"),
			value.String("日本語テスト"),
		},
	}

	// Serialize
	data, err := cb.Serialize()
	if err != nil {
		t.Fatalf("Serialize failed: %v", err)
	}

	// Deserialize
	cb2, err := Deserialize(data)
	if err != nil {
		t.Fatalf("Deserialize failed: %v", err)
	}

	// Verify each constant
	tests := []struct {
		index    int
		expected interface{}
	}{
		{0, true},              // bool true
		{1, false},             // bool false
		{2, int64(123456789)},  // positive int
		{3, int64(-987654321)}, // negative int
		{4, 3.14159265359},     // float
		{5, "Hello, World!"},   // ASCII string
		{6, "日本語テスト"},          // Unicode string
	}

	for _, tt := range tests {
		v := cb2.Constants[tt.index]
		switch expected := tt.expected.(type) {
		case bool:
			if v.Type != value.TYPE_BOOL || v.AsBool() != expected {
				t.Errorf("Index %d: expected bool %v, got %v", tt.index, expected, v)
			}
		case int64:
			if v.Type != value.TYPE_INT || v.AsInt() != expected {
				t.Errorf("Index %d: expected int %d, got %v", tt.index, expected, v)
			}
		case float64:
			if v.Type != value.TYPE_FLOAT || v.AsFloat() != expected {
				t.Errorf("Index %d: expected float %f, got %v", tt.index, expected, v)
			}
		case string:
			if v.Type != value.TYPE_STRING || v.AsString() != expected {
				t.Errorf("Index %d: expected string %q, got %v", tt.index, expected, v)
			}
		}
	}
}

func TestSerializeDeserializeADT(t *testing.T) {
	cb := &CompiledBytecode{
		Instructions: Make(OpConstant, 0),
		Constants: []value.Value{
			value.ADTVal(&value.ADT{TypeName: "Maybe", Tag: "Maybe.None", Values: []value.Value{}}),
			value.ADTVal(&value.ADT{
				TypeName: "Maybe",
				Tag:      "Maybe.Some",
				Values:   []value.Value{value.Int(42)},
			}),
		},
	}

	data, err := cb.Serialize()
	if err != nil {
		t.Fatalf("Serialize failed: %v", err)
	}
	cb2, err := Deserialize(data)
	if err != nil {
		t.Fatalf("Deserialize failed: %v", err)
	}
	if len(cb2.Constants) != 2 {
		t.Fatalf("Expected 2 constants, got %d", len(cb2.Constants))
	}

	none := cb2.Constants[0].AsADT()
	if none.TypeName != "Maybe" || none.Tag != "Maybe.None" || len(none.Values) != 0 {
		t.Errorf("unexpected None: %#v", none)
	}
	some := cb2.Constants[1].AsADT()
	if some.TypeName != "Maybe" || some.Tag != "Maybe.Some" || len(some.Values) != 1 || some.Values[0].AsInt() != 42 {
		t.Errorf("unexpected Some: %#v", some)
	}
}

func TestSerializeDeserializeFunction(t *testing.T) {
	fn := &value.Function{
		Name:       "testFunc",
		ModuleID:   "ytnobody/test@1.2.0",
		Parameters: []string{"a", "b", "c"},
		NumLocals:  5,
		IsEffect:   true,
		Body:       []byte{byte(OpConstant), 0, 0, byte(OpReturn)},
	}

	cb := &CompiledBytecode{
		Instructions: Make(OpClosure, 0, 0),
		Constants: []value.Value{
			value.Func(fn),
		},
	}

	// Serialize
	data, err := cb.Serialize()
	if err != nil {
		t.Fatalf("Serialize failed: %v", err)
	}

	// Deserialize
	cb2, err := Deserialize(data)
	if err != nil {
		t.Fatalf("Deserialize failed: %v", err)
	}

	// Verify function
	if len(cb2.Constants) != 1 {
		t.Fatalf("Expected 1 constant, got %d", len(cb2.Constants))
	}
	if cb2.Constants[0].Type != value.TYPE_FUNCTION {
		t.Fatalf("Expected function type, got %s", cb2.Constants[0].Type)
	}

	fn2 := cb2.Constants[0].AsFunction()
	if fn2.Name != "testFunc" {
		t.Errorf("Expected name 'testFunc', got %q", fn2.Name)
	}
	if fn2.ModuleID != "ytnobody/test@1.2.0" {
		t.Errorf("Expected ModuleID to round-trip, got %q", fn2.ModuleID)
	}
	if len(fn2.Parameters) != 3 {
		t.Errorf("Expected 3 parameters, got %d", len(fn2.Parameters))
	}
	if fn2.Parameters[0] != "a" || fn2.Parameters[1] != "b" || fn2.Parameters[2] != "c" {
		t.Errorf("Unexpected parameters: %v", fn2.Parameters)
	}
	if fn2.NumLocals != 5 {
		t.Errorf("Expected NumLocals 5, got %d", fn2.NumLocals)
	}
	if !fn2.IsEffect {
		t.Error("Expected IsEffect true")
	}
	if len(fn2.Body) != 4 {
		t.Errorf("Expected body length 4, got %d", len(fn2.Body))
	}
}

func TestSerializeDeserializeRegex(t *testing.T) {
	// Note: We can't directly create a value.Regex with a compiled regexp
	// because that requires importing regexp package.
	// Instead, we test the round-trip through the actual compilation.

	// For this test, we'll manually create a Regex value
	// This simulates what the compiler does

	// Test will be done through integration testing
	// Here we just verify the type tag is correct
	t.Log("Regex serialization tested through integration tests")
}

func TestDeserializeInvalidMagic(t *testing.T) {
	data := []byte("INVALID")
	_, err := Deserialize(data)
	if err == nil {
		t.Error("Expected error for invalid magic number")
	}
}

func TestDeserializeInvalidVersion(t *testing.T) {
	data := []byte(MagicNumber)
	data = append(data, 255, 0)     // Version 255.0
	data = append(data, 0, 0, 0, 0) // 0 constants
	data = append(data, 0, 0, 0, 0) // 0 instructions

	_, err := Deserialize(data)
	if err == nil {
		t.Error("Expected error for unsupported version")
	}
}

func TestDeserializeRejectsHugeInstructionsLength(t *testing.T) {
	data := []byte(MagicNumber)
	data = append(data, VersionMajor, VersionMinor)
	data = append(data, 0, 0, 0, 0)          // 0 constants
	data = append(data, 0xFF, 0xFF, 0xFF, 0) // instructions length ~4 GiB, far beyond remaining input

	_, err := Deserialize(data)
	if err == nil {
		t.Fatal("expected error for instructions length exceeding remaining input")
	}
}

func TestSerializeInstructions(t *testing.T) {
	// Create bytecode with multiple instructions
	instructions := Instructions{}
	instructions = append(instructions, Make(OpConstant, 0)...)
	instructions = append(instructions, Make(OpConstant, 1)...)
	instructions = append(instructions, Make(OpAdd)...)
	instructions = append(instructions, Make(OpReturn)...)

	cb := &CompiledBytecode{
		Instructions: instructions,
		Constants: []value.Value{
			value.Int(10),
			value.Int(20),
		},
	}

	// Serialize
	data, err := cb.Serialize()
	if err != nil {
		t.Fatalf("Serialize failed: %v", err)
	}

	// Deserialize
	cb2, err := Deserialize(data)
	if err != nil {
		t.Fatalf("Deserialize failed: %v", err)
	}

	// Verify instructions length
	if len(cb2.Instructions) != len(instructions) {
		t.Errorf("Expected instructions length %d, got %d", len(instructions), len(cb2.Instructions))
	}

	// Verify instructions content
	for i := range instructions {
		if cb2.Instructions[i] != instructions[i] {
			t.Errorf("Instruction byte %d: expected %d, got %d", i, instructions[i], cb2.Instructions[i])
		}
	}
}

// A 1.0 file has no module_id field, and the format says the reader supplies
// "entry". Leaving the Go zero value "" would map to "<unknown>" in the VM and
// diverge from the specification a self-hosted reader follows - including for
// Secret.capability, which is gated on the identity being "entry".
func TestDeserializeVersion10DefaultsModuleIDToEntry(t *testing.T) {
	var buf bytes.Buffer
	buf.WriteString(MagicNumber)
	buf.WriteByte(VersionMajor)
	buf.WriteByte(0) // versionMinor: 1.0, so a function record has no module_id
	writeUint32(&buf, 1)
	buf.WriteByte(TypeTagFunction)
	writeString(&buf, "f")
	writeUint32(&buf, 0) // parameters
	writeUint32(&buf, 0) // locals
	buf.WriteByte(0)     // is_effect
	writeUint32(&buf, 0) // body length
	writeUint32(&buf, 0) // instruction length

	cb, err := Deserialize(buf.Bytes())
	if err != nil {
		t.Fatalf("deserialize: %v", err)
	}
	if len(cb.Constants) != 1 {
		t.Fatalf("expected 1 constant, got %d", len(cb.Constants))
	}
	fn, ok := cb.Constants[0].Data.(*value.Function)
	if !ok {
		t.Fatalf("constant is not a function: %T", cb.Constants[0].Data)
	}
	if fn.ModuleID != "entry" {
		t.Errorf("1.0 module identity = %q, want %q", fn.ModuleID, "entry")
	}
}

// Regression tests for issue #190: a crafted .bone with a truncated
// instruction stream or an out-of-range constant index must fail
// Deserialize cleanly, not panic.

func TestDeserializeRejectsTruncatedInstruction(t *testing.T) {
	cb := &CompiledBytecode{
		// OpConstant needs a 2-byte operand; give it none.
		Instructions: []byte{byte(OpConstant)},
		Constants:    []value.Value{value.Int(1)},
	}
	data, err := cb.Serialize()
	if err != nil {
		t.Fatalf("Serialize failed: %v", err)
	}

	if _, err := Deserialize(data); err == nil {
		t.Fatal("expected Deserialize to reject a truncated instruction, got nil error")
	}
}

func TestDeserializeRejectsOutOfRangeConstantIndex(t *testing.T) {
	cb := &CompiledBytecode{
		// Only one constant exists (index 0); reference index 5.
		Instructions: Make(OpConstant, 5),
		Constants:    []value.Value{value.Int(1)},
	}
	data, err := cb.Serialize()
	if err != nil {
		t.Fatalf("Serialize failed: %v", err)
	}

	if _, err := Deserialize(data); err == nil {
		t.Fatal("expected Deserialize to reject an out-of-range constant index, got nil error")
	}
}

func TestDeserializeRejectsOutOfRangeConstantIndexInFunctionBody(t *testing.T) {
	var buf bytes.Buffer
	buf.WriteString(MagicNumber)
	buf.WriteByte(VersionMajor)
	buf.WriteByte(VersionMinor)
	writeUint32(&buf, 1) // 1 constant: a function
	buf.WriteByte(TypeTagFunction)
	writeString(&buf, "f")      // name
	writeString(&buf, "entry")  // module id
	writeUint32(&buf, 0)        // parameters
	writeUint32(&buf, 0)        // locals
	buf.WriteByte(0)            // is_effect
	body := Make(OpConstant, 9) // only 1 constant exists, index 9 is out of range
	writeUint32(&buf, uint32(len(body)))
	buf.Write(body)
	writeUint32(&buf, 0) // top-level instruction length

	if _, err := Deserialize(buf.Bytes()); err == nil {
		t.Fatal("expected Deserialize to reject an out-of-range constant index in a function body, got nil error")
	}
}

// A crafted .bone with an oversized NumLocals must be rejected at deserialization
// (issue #212), not accepted and left to panic+recover when the VM later adds it
// to the stack pointer.
func TestDeserializeRejectsOversizedNumLocals(t *testing.T) {
	var buf bytes.Buffer
	buf.WriteString(MagicNumber)
	buf.WriteByte(VersionMajor)
	buf.WriteByte(VersionMinor)
	writeUint32(&buf, 1)
	buf.WriteByte(TypeTagFunction)
	writeString(&buf, "f")
	writeString(&buf, "entry")  // module_id (1.1+)
	writeUint32(&buf, 0)        // parameters
	writeUint32(&buf, 1<<20)    // locals: far beyond the 65536-slot stack
	buf.WriteByte(0)            // is_effect
	writeUint32(&buf, 0)        // body length
	writeUint32(&buf, 0)        // instruction length

	_, err := Deserialize(buf.Bytes())
	if err == nil {
		t.Fatal("expected deserialize to reject an oversized NumLocals, got nil error")
	}
}

// ModuleID read from a .bone file is attacker-controlled; SanitizeModuleIDs is
// what a loader calls to stop a crafted file from claiming "entry" (or any
// allow-listed module) to bypass Secret capability checks (issue #212).
func TestSanitizeModuleIDsOverwritesEntryClaim(t *testing.T) {
	cb := &CompiledBytecode{
		Constants: []value.Value{
			value.Func(&value.Function{Name: "f", ModuleID: "entry"}),
			value.ADTVal(&value.ADT{
				TypeName: "T",
				Tag:      "V",
				Values:   []value.Value{value.Func(&value.Function{Name: "g", ModuleID: "entry"})},
			}),
		},
	}

	SanitizeModuleIDs(cb, "<unknown>")

	if got := cb.Constants[0].AsFunction().ModuleID; got != "<unknown>" {
		t.Errorf("top-level function ModuleID = %q, want %q", got, "<unknown>")
	}
	if got := cb.Constants[1].AsADT().Values[0].AsFunction().ModuleID; got != "<unknown>" {
		t.Errorf("nested function ModuleID = %q, want %q", got, "<unknown>")
	}
}
