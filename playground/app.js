// ============================================================
// Example code snippets
// ============================================================
const EXAMPLES = {
  hello: `use core.io!;

"Hello, Calcium!" !> io.say;

name = "World";
concat("Hello, ", name, "!") !> io.say;`,

  fibonacci: `use core.io!;

func fib(n) =
  if n <= 1 then n
  else fib(n - 1) + fib(n - 2);

// Print first 10 Fibonacci numbers
func print_fibs(i) =
  if i > 10 then null
  else {
    concat("fib(", to_string(i), ") = ", to_string(fib(i))) !> io.say;
    print_fibs(i + 1)
  };

print_fibs(0);`,

  pattern: `use core.io!;

// Pattern matching example
func describe(x) = match x
  0     => "zero"
  1     => "one"
  n     => concat("number: ", to_string(n));

describe(0) !> io.say;
describe(1) !> io.say;
describe(42) !> io.say;

// Matching on lists
func list_info(lst) = match lst
  []       => "empty list"
  [x]      => concat("single element: ", to_string(x))
  [x, ..rest] => concat("head: ", to_string(x), ", tail length: ", to_string(len(rest)));

list_info([]) !> io.say;
list_info([42]) !> io.say;
list_info([1, 2, 3, 4]) !> io.say;`,

  adt: `use core.io!;

// Algebraic Data Types
type Shape =
  Circle(radius)
  | Rectangle(width, height)
  | Triangle(base, height);

func area(shape) = match shape
  Circle(r)          => 3.14159 * r * r
  Rectangle(w, h)    => w * h
  Triangle(b, h)     => 0.5 * b * h;

func describe(shape) = match shape
  Circle(r)          => concat("Circle(r=", to_string(r), ")")
  Rectangle(w, h)    => concat("Rectangle(", to_string(w), "x", to_string(h), ")")
  Triangle(b, h)     => concat("Triangle(b=", to_string(b), ", h=", to_string(h), ")");

shapes = [Circle(5.0), Rectangle(4.0, 6.0), Triangle(3.0, 8.0)];

func print_shapes(lst) = match lst
  [] => null
  [s, ..rest] => {
    concat(describe(s), " -> area = ", to_string(area(s))) !> io.say;
    print_shapes(rest)
  };

print_shapes(shapes);`,

  'higher-order': `use core.io!;

// Higher-order functions
numbers = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10];

// Map: double each number
doubled = map(numbers, fn(x) => x * 2);
concat("Doubled: ", to_string(doubled)) !> io.say;

// Filter: keep even numbers
evens = filter(numbers, fn(x) => x % 2 == 0);
concat("Evens: ", to_string(evens)) !> io.say;

// Reduce: sum all numbers
total = reduce(numbers, 0, fn(acc, x) => acc + x);
concat("Sum: ", to_string(total)) !> io.say;

// Compose operations
result = numbers
  |> filter(_, fn(x) => x % 2 != 0)
  |> map(_, fn(x) => x * x)
  |> reduce(_, 0, fn(acc, x) => acc + x);
concat("Sum of squares of odds: ", to_string(result)) !> io.say;`,

  pipeline: `use core.io!;

// Pipeline operator |> and effect operator !>
words = ["calcium", "is", "functional", "and", "fun"];

// Using pipeline to transform data
result = words
  |> map(_, fn(w) => to_upper(w))
  |> filter(_, fn(w) => len(w) > 2);

result !> io.say;

// Chaining with effect operator
"Pipeline and effects in Calcium:" !> io.say;
42 |> to_string |> fn(s) => concat("The answer is: ", s) |> io.say;`,
};

// ============================================================
// CodeMirror editor setup
// ============================================================
let editor;

function initEditor() {
  // Simple Calcium syntax highlighting mode (based on Haskell-like syntax)
  CodeMirror.defineMode('calcium', function() {
    const keywords = /^(use|fn|func|if|then|else|match|type|let|in|and|or|not|true|false|null)\b/;
    const operators = /^[+\-*\/%|><=!&^~]+/;
    const builtinFuncs = /^(map|filter|reduce|len|concat|to_string|to_upper|to_lower|to_int|to_float|print|println|say|push|pop|keys|values|type_of)\b/;

    return {
      token: function(stream) {
        if (stream.eatSpace()) return null;

        // Comments
        if (stream.match('//')) {
          stream.skipToEnd();
          return 'comment';
        }

        // Strings
        if (stream.match('"')) {
          while (!stream.eol()) {
            if (stream.next() === '"') break;
          }
          return 'string';
        }

        // Numbers
        if (stream.match(/^-?[0-9]+(\.[0-9]+)?/)) return 'number';

        // Keywords
        if (stream.match(keywords)) return 'keyword';

        // Builtin functions
        if (stream.match(builtinFuncs)) return 'builtin';

        // Types (capitalized identifiers)
        if (stream.match(/^[A-Z][a-zA-Z0-9_]*/)) return 'type';

        // Identifiers
        if (stream.match(/^[a-z_][a-zA-Z0-9_]*/)) return 'variable';

        // Operators
        if (stream.match(operators)) return 'operator';

        stream.next();
        return null;
      }
    };
  });

  editor = CodeMirror.fromTextArea(document.getElementById('codeInput'), {
    mode: 'calcium',
    theme: 'dracula',
    lineNumbers: true,
    autoCloseBrackets: true,
    matchBrackets: true,
    tabSize: 2,
    indentWithTabs: false,
    lineWrapping: false,
    extraKeys: {
      'Ctrl-Enter': runCode,
      'Cmd-Enter': runCode,
      'Ctrl-/': 'toggleComment',
    },
  });

  // Set the default example
  editor.setValue(EXAMPLES['hello']);
}

// ============================================================
// WASM loading
// ============================================================
async function loadWasm() {
  const statusEl = document.getElementById('wasmStatus');
  try {
    const go = new Go();
    const result = await WebAssembly.instantiateStreaming(
      fetch('calcium.wasm'),
      go.importObject
    );
    go.run(result.instance);
    setStatus('ready', '● Ready');
    document.getElementById('runBtn').disabled = false;
  } catch (err) {
    console.error('Failed to load WASM:', err);
    setStatus('error', '✗ Runtime unavailable');
    // Still allow editing but show error
    showBuildInstructions();
  }
}

function setStatus(type, text) {
  const el = document.getElementById('wasmStatus');
  el.className = 'status-badge ' + type;
  el.innerHTML = type === 'loading'
    ? '<span class="loading-spinner"></span> ' + text
    : text;
}

function showBuildInstructions() {
  const output = document.getElementById('outputContent');
  output.className = 'output-content output-error';
  output.textContent =
    'WebAssembly runtime not found.\n\n' +
    'To build the runtime, run:\n\n' +
    '  GOOS=js GOARCH=wasm go build -o playground/calcium.wasm ./cmd/playground-wasm/\n\n' +
    'Then serve this directory with an HTTP server:\n\n' +
    '  go run ./cmd/playground-server/\n\n' +
    'Or use any static file server.';
  document.getElementById('runBtn').disabled = false;
  document.getElementById('runBtn').textContent = '▶ Run (demo mode)';
}

// ============================================================
// Run code
// ============================================================
function runCode() {
  const code = editor.getValue();
  const output = document.getElementById('outputContent');
  const runTimeEl = document.getElementById('runTime');

  if (typeof runCalcium === 'undefined') {
    output.className = 'output-content output-error';
    output.textContent = 'Error: WebAssembly runtime not loaded.\nBuild calcium.wasm first.';
    return;
  }

  const start = performance.now();
  let result;
  try {
    result = runCalcium(code);
  } catch (err) {
    output.className = 'output-content output-error';
    output.textContent = 'Internal error: ' + err.message;
    return;
  }
  const elapsed = (performance.now() - start).toFixed(1);
  runTimeEl.textContent = elapsed + 'ms';

  if (result.error && result.error.length > 0) {
    output.className = 'output-content output-error';
    output.textContent = result.error;
  } else if (result.output.length === 0) {
    output.className = 'output-content empty';
    output.textContent = '(no output)';
  } else {
    output.className = 'output-content output-success';
    output.textContent = result.output;
  }
}

function clearOutput() {
  const output = document.getElementById('outputContent');
  output.className = 'output-content empty';
  output.textContent = 'Run your code to see output here';
  document.getElementById('runTime').textContent = '';
}

function loadExample(name) {
  if (EXAMPLES[name]) {
    editor.setValue(EXAMPLES[name]);
    editor.focus();
    clearOutput();
  }
}

// ============================================================
// Init
// ============================================================
document.addEventListener('DOMContentLoaded', function() {
  // Bind UI actions here instead of inline onclick="" attributes, which
  // CSP's script-src blocks once 'unsafe-inline' is removed.
  document.getElementById('clearBtn').addEventListener('click', clearOutput);
  document.getElementById('runBtn').addEventListener('click', runCode);
  document.querySelectorAll('.example-chip').forEach(function(chip) {
    chip.addEventListener('click', function() {
      loadExample(chip.dataset.example);
    });
  });

  initEditor();
  loadWasm();
});
