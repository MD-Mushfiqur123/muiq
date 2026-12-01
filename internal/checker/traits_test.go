package checker

import (
	"strings"
	"testing"
)

func TestTraitObjectAndDefault(t *testing.T) {
	if errs := checkGenSrc(t, `trait Area { fn area(self) -> float }
struct Circle { r: float }
impl Area for Circle { fn area(self) -> float { return self.r } }
fn main() {
    let c = Circle{r: 1.0}
    let d: Area = c
    print(d.area())
}`); len(errs) != 0 {
		t.Fatalf("expected no errors, got %v", errs)
	}
}

func TestTraitDefaultBody(t *testing.T) {
	if errs := checkGenSrc(t, `trait Desc { fn describe(self) -> str { return "shape" } }
struct Circle { r: float }
impl Desc for Circle { }
fn main() {
    let d: Desc = Circle{r: 1.0}
    print(d.describe())
}`); len(errs) != 0 {
		t.Fatalf("expected no errors, got %v", errs)
	}
}

func TestTraitMissingMethod(t *testing.T) {
	errs := checkGenSrc(t, `trait Area { fn area(self) -> float }
struct Circle { r: float }
impl Area for Circle { }
fn main() { }`)
	if len(errs) != 1 || !strings.Contains(errs[0], "missing method 'area'") {
		t.Fatalf("want missing-method error, got %v", errs)
	}
}

func TestTraitBadSig(t *testing.T) {
	errs := checkGenSrc(t, `trait Area { fn area(self) -> float }
struct Circle { r: float }
impl Area for Circle { fn area(self) -> int { return 1 } }
fn main() { }`)
	if len(errs) != 1 || errs[0][:7] != "MQ3003:" || !strings.Contains(errs[0], "does not match trait 'Area'") {
		t.Fatalf("want sig-mismatch MQ3003, got %v", errs)
	}
}

func TestTraitDupImpl(t *testing.T) {
	errs := checkGenSrc(t, `trait Area { fn area(self) -> float }
struct Circle { r: float }
impl Area for Circle { fn area(self) -> float { return self.r } }
impl Area for Circle { fn area(self) -> float { return self.r } }
fn main() { }`)
	if len(errs) != 1 || errs[0][:7] != "MQ3002:" || !strings.Contains(errs[0], "duplicate impl") {
		t.Fatalf("want duplicate impl MQ1002, got %v", errs)
	}
}

func TestTraitUnknownInImpl(t *testing.T) {
	errs := checkGenSrc(t, `struct Circle { r: float }
impl Area for Circle { }
fn main() { }`)
	if len(errs) != 1 || !strings.Contains(errs[0], "unknown trait 'Area'") {
		t.Fatalf("want unknown-trait error, got %v", errs)
	}
}

func TestTraitBoundFail(t *testing.T) {
	errs := checkGenSrc(t, `trait Area { fn area(self) -> float }
struct Plain { x: int }
fn render[T: Area](d: T) -> float { return d.area() }
fn main() { print(render(Plain{x: 1})) }`)
	if len(errs) != 1 || errs[0][:7] != "MQ3003:" || !strings.Contains(errs[0], "does not implement trait 'Area'") {
		t.Fatalf("want bound-failure MQ3003, got %v", errs)
	}
}

func TestTraitBoundOk(t *testing.T) {
	if errs := checkGenSrc(t, `trait Area { fn area(self) -> float }
struct Circle { r: float }
impl Area for Circle { fn area(self) -> float { return self.r } }
fn render[T: Area](d: T) -> float { return d.area() }
fn main() { print(render(Circle{r: 1.0})) }`); len(errs) != 0 {
		t.Fatalf("expected no errors, got %v", errs)
	}
}

func TestTraitTParamNoMethod(t *testing.T) {
	errs := checkGenSrc(t, `fn f[T](x: T) -> int { return x.nope() }
fn main() { print(f(1)) }`)
	if len(errs) == 0 || !strings.Contains(errs[0], "has no method 'nope'") || !strings.Contains(errs[0], "add a trait bound") {
		t.Fatalf("want tparam no-method hint, got %v", errs)
	}
}

func TestTraitObjectFieldDenied(t *testing.T) {
	errs := checkGenSrc(t, `trait Area { fn area(self) -> float }
struct Circle { r: float }
impl Area for Circle { fn area(self) -> float { return self.r } }
fn main() {
    let d: Area = Circle{r: 1.0}
    print(d.r)
}`)
	if len(errs) != 1 || !strings.Contains(errs[0], "trait objects have no fields") {
		t.Fatalf("want trait-object field error, got %v", errs)
	}
}

func TestTraitUnknownMethod(t *testing.T) {
	errs := checkGenSrc(t, `trait Area { fn area(self) -> float }
struct Circle { r: float }
impl Area for Circle { fn area(self) -> float { return self.r } }
fn main() {
    let d: Area = Circle{r: 1.0}
    print(d.zoom())
}`)
	if len(errs) != 1 || !strings.Contains(errs[0], "trait 'Area' has no method 'zoom'") {
		t.Fatalf("want unknown trait method, got %v", errs)
	}
}

func TestTraitPolymorphicArray(t *testing.T) {
	if errs := checkGenSrc(t, `trait Area { fn area(self) -> float }
struct Circle { r: float }
struct Square { s: float }
impl Area for Circle { fn area(self) -> float { return self.r } }
impl Area for Square { fn area(self) -> float { return self.s } }
fn main() {
    let xs: [Area] = [Circle{r: 1.0}, Square{s: 2.0}]
    for x in xs {
        print(x.area())
    }
}`); len(errs) != 0 {
		t.Fatalf("expected no errors, got %v", errs)
	}
}

func TestTraitSameMethodNameTwoStructs(t *testing.T) {
	if errs := checkGenSrc(t, `trait Area { fn area(self) -> float }
struct Circle { r: float }
struct Square { s: float }
impl Area for Circle { fn area(self) -> float { return self.r } }
impl Area for Square { fn area(self) -> float { return self.s } }
fn main() { }`); len(errs) != 0 {
		t.Fatalf("two structs may share a method name, got %v", errs)
	}
}
