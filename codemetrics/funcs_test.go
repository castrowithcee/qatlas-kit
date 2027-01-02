package codemetrics

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

const goSample = `package shop

// Doc comment, not part of the function.
func Plain(a, b bool) {
	if a && b || a {
	}
}

type Cart[K any] struct{}

func (c *Cart[K]) Add(xs []int, x int, ch chan int) {
	for range xs {
	}
	switch x {
	case 1:
	case 2, 3:
	default:
	}
	select {
	case <-ch:
	default:
	}
	func() {
		if x > 0 {
		}
	}()
}

func (Cart[K]) Size() int { return 0 }
`

// braceSamples lists the invented sources in testdata/funcs with the functions they hold: name, first and last
// line and complexity. Braces in strings, comments and character literals, closures and lambdas, and
// annotations are in the samples to show that they change nothing.
var braceSamples = map[string]string{
	"sample.js":    "plain 2-11 6, arrow 13-17 2, Cart.constructor 20-22 1, Cart.total 24-34 4, noop 37-37 1",
	"sample.ts":    "Box.area 6-9 3, Box.scale 14-19 2, parse 22-28 2",
	"sample.php":   "Cart.total 7-19 8, Cart.name 21-21 1, helper 24-26 1",
	"Sample.java":  "Sample.toString 6-8 1, Sample.count 10-33 10, Sample.Visitor.visit 36-36 1, Sample.Sample 39-40 1",
	"Sample.kt":    "Cart.total 5-19 8, Cart.make 22-22 1, first 28-33 2",
	"sample.c":     "clamp 7-13 4, main 15-29 6",
	"sample.cpp":   "Cart.Cart 8-8 1, Cart.total 10-17 5, Helper.run 23-26 2",
	"Sample.cs":    "Cart.Total 9-22 8, Cart.Run 24-27 2",
	"sample.rs":    "Cart.total 7-22 8, Cart.fmt 26-28 1, it_works 34-36 2",
	"sample.swift": "Cart.init 6-9 2, Cart.total 12-28 7, helper 32-34 1",
	"sample.sh":    "greet 4-12 5, run-all 14-21 5, cleanup 23-26 2",
}

func describe(fs []Func) string {
	var out []string
	for _, f := range fs {
		out = append(out, fmt.Sprintf("%s %d-%d %d", f.Name, f.Start, f.End, f.Complexity))
	}
	return strings.Join(out, ", ")
}

const pySample = `import os

@decorator
def plain(a, b):
    """Docstring with if and for."""
    if a and b or a:  # if in a comment
        return "if for while"
    return [x for x in b if x]

class Cart:
    def add(self, x):
        def inner(y):
            return y if y else 0
        f = lambda z: z and x
        for i in x:
            pass
        return inner(x)

    async def size(self):
        return 0

def multi(
    a,
):
    while a:
        try:
            pass
        except ValueError:
            pass
`

const rbSample = `# if in a comment
module Shop
  class Cart
    def add(x)
      puts "if while end" # end
      if x && x > 1 || x.nil?
        x = 1 unless x
      end
      items.each do |i|
        i.times { |j| j }
      end
      y = x ? 1 : 2
      return y
    end

    def self.build = new

    def size() = 0

    def name=(v)
      @name = v if v
    end
  end
end

def top(a)
  case a
  when 1 then :end
  when 2
    begin
      a
    rescue => e
      e
    end
  end
  while a do a = nil end
end
`

func TestGoFuncsMeasuresLengthAndComplexity(t *testing.T) {
	// Plain: 1 + if + && + ||. Cart.Add: 1 + range + 2 cases + comm case + closure if. The doc comment is outside.
	want := "Plain 4-7 4, Cart.Add 11-27 6, Cart.Size 29-29 1"
	for name, src := range map[string]string{"lf": goSample, "crlf": strings.ReplaceAll(goSample, "\n", "\r\n")} {
		f := measured(t, "a.go", src)
		if describe(f.Funcs) != want || f.FuncErr != "" {
			t.Fatalf("%s: got %q %q, want %q", name, describe(f.Funcs), f.FuncErr, want)
		}
		if f.Funcs[1].Lines() != 17 || f.Funcs[1].Path != "a.go" {
			t.Fatalf("%+v", f.Funcs[1])
		}
	}
}

func TestSampleFunctions(t *testing.T) {
	for name, want := range braceSamples {
		src, err := os.ReadFile(filepath.Join("testdata", "funcs", name))
		if err != nil {
			t.Fatal(err)
		}
		for ends, text := range map[string]string{"lf": string(src), "crlf": strings.ReplaceAll(string(src), "\n", "\r\n")} {
			f := measured(t, name, text)
			if got := describe(f.Funcs); got != want || f.FuncErr != "" {
				t.Errorf("%s %s: got %q, %q\nwant %q", name, ends, got, f.FuncErr, want)
			}
		}
	}
}

func TestPythonFuncs(t *testing.T) {
	// plain: 1 + if + and + or + comprehension for and if. add: 1 + the if and the and of the inner parts + for.
	want := "plain 4-8 6, Cart.add 11-17 4, Cart.size 19-20 1, multi 22-29 3"
	for name, src := range map[string]string{
		"lf":   pySample,
		"crlf": strings.ReplaceAll(pySample, "\n", "\r\n"),
		"tabs": strings.ReplaceAll(pySample, "    ", "\t"),
	} {
		if got := describe(measured(t, "a.py", src).Funcs); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
}

func TestRubyFuncs(t *testing.T) {
	// add: 1 + if + && + || + unless + ternary. top: 1 + two when + rescue + while.
	want := "Cart.add 4-14 6, Cart.build 16-16 1, Cart.size 18-18 1, Cart.name= 20-22 2, top 26-37 5"
	for name, src := range map[string]string{
		"lf":   rbSample,
		"crlf": strings.ReplaceAll(rbSample, "\n", "\r\n"),
		"tabs": strings.ReplaceAll(rbSample, "  ", "\t"),
	} {
		if got := describe(measured(t, "a.rb", src).Funcs); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}
}

func TestBraceFindersKeepObjectsInParametersInTheHead(t *testing.T) {
	src := "function f({ a, b }) {\n  if (a) { return b; }\n}\n\ndescribe(\"x\", () => {\n  function inner() {}\n});\n"
	if got, want := describe(measured(t, "a.js", src).Funcs), "f 1-3 2, inner 6-6 1"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestFileThatDoesNotParseKeepsItsNumbers(t *testing.T) {
	for name, src := range map[string]string{
		"a.go": "package a\n\nfunc broken( {\n",
		"a.js": "function f() {\n\n// c\n",
		"b.js": "a\n\n}\n",
	} {
		f := measured(t, name, src)
		if f.Lines != 3 && f.Lines != 4 || f.Blank != 1 || len(f.Funcs) != 0 || f.FuncErr == "" {
			t.Errorf("%s: %+v", name, f)
		}
	}
	if f := measured(t, "a.vue", "function f() {}\n"); len(f.Funcs) != 0 || f.FuncErr != "" {
		t.Errorf("a language without functions: %+v", f)
	}
}

func TestGeneratedGoBelowALicenseIsNotMeasured(t *testing.T) {
	license := strings.Repeat("// License.\n", 20) + "\n// Code generated by tool. DO NOT EDIT.\n\npackage a\n\n"
	for _, src := range []string{license + "func F() {}\n", license + "func broken( {\n",
		strings.ReplaceAll(license, "\n", "\r\n")} {
		if _, err := Measure("a.go", []byte(src)); !errors.Is(err, ErrGenerated) {
			t.Errorf("%q: err %v", src[len(src)-20:], err)
		}
	}
}

func TestLineDirectivesDoNotMoveAFunction(t *testing.T) {
	f := measured(t, "a.go", "package a\n\n//line b.go:9000\nfunc F() {\n}\n")
	if got := describe(f.Funcs); got != "F 4-5 1" {
		t.Fatalf("got %q", got)
	}
}

func TestLargeFileHasNoFunctions(t *testing.T) {
	head := "package a\n\nfunc F() {}\n"
	src := head + strings.Repeat("\n", maxFuncSource-len(head))
	if f := measured(t, "a.go", src); len(f.Funcs) != 1 || f.FuncErr != "" {
		t.Fatalf("at the bound: %q", f.FuncErr)
	}
	f := measured(t, "a.go", src+"\n")
	if len(f.Funcs) != 0 || f.FuncErr == "" || f.Lines != maxFuncSource-len(head)+4 || f.Chars != maxFuncSource+1 {
		t.Fatalf("above the bound: %d lines, %d characters, %q", f.Lines, f.Chars, f.FuncErr)
	}
}

// Each of these takes minutes or overflows the stack if a finder reads something once per occurrence or
// recurses into it without bound.
func TestHostileContentIsBounded(t *testing.T) {
	long := strings.Repeat("A", 100_000)
	rep := func(unit string) string { return strings.Repeat(unit, 1<<20/len(unit)) }
	for name, c := range map[string]struct{ file, src string }{
		"go chain":        {"a.go", "package a\nvar x = a" + rep("+a")},
		"go parentheses":  {"a.go", "package a\nvar x = " + rep("(")},
		"go blocks":       {"a.go", "package a\nfunc f() {" + rep("{")},
		"braces":          {"a.js", rep("{")},
		"open braces":     {"a.js", "(" + rep("{")},
		"callbacks":       {"a.js", "f(" + rep("(){}") + ")"},
		"function words":  {"a.js", rep("function ") + "{}"},
		"generics":        {"a.kt", rep("fun < ") + "{}"},
		"dotted name":     {"a.js", "a" + rep(".a") + " = () => {}"},
		"nested types":    {"a.java", rep("class A{") + rep("f(){}") + rep("}")},
		"long type":       {"a.java", "class " + long + "{" + rep("f(){}") + "}"},
		"long class":      {"a.py", "class " + long + ":\n" + rep(" def f():pass\n")},
		"one-line defs":   {"a.rb", rep("def a=1;")},
		"open parameters": {"a.rb", rep("def a(")},
		"def list":        {"a.rb", rep("def,")},
		"deep defs":       {"a.rb", rep("begin;") + rep("def a=1;")},
		"long module":     {"a.rb", "class " + long + "\n" + rep("def a;end\n") + "end\n"},
		"shell expansion": {"a.sh", rep("${")},
	} {
		t.Run(name, func(t *testing.T) {
			for _, f := range measured(t, c.file, c.src).Funcs {
				if len(f.Name) > maxNameBytes+len("…") || !utf8.ValidString(f.Name) {
					t.Fatalf("name of %d bytes", len(f.Name))
				}
			}
		})
	}
}
