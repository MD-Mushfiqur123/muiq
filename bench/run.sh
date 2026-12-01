#!/usr/bin/env sh
# Reproducible micro-benchmark for the muiq VM.
# Usage: sh bench/run.sh [N]            (N = fib argument, default 30)
#       MUIQ_BIN=path MONKEY_BIN=path TENGO_BIN=path sh bench/run.sh 35
set -e
N=${1:-30}
MUIQ_BIN=${MUIQ_BIN:-./bin/muiq}
cd "$(dirname "$0")/.."

cat > /tmp/muiq-bench-$N.muiq <<PROG
fn fib(n: int) -> int {
    if n < 2 { return n }
    return fib(n - 1) + fib(n - 2)
}
fn main() { print(fib($N)) }
PROG

echo "== muiq VM: fib($N) =="
for i in 1 2 3; do
    t0=$(date +%s.%N)
    "$MUIQ_BIN" run /tmp/muiq-bench-$N.muiq >/dev/null
    t1=$(date +%s.%N)
    echo "  run $i: $(awk "BEGIN{printf \"%.3fs\", $t1-$t0}")"
done

if [ -n "$MONKEY_BIN" ] && [ -x "$MONKEY_BIN" ]; then
    echo "== monkey VM: fib($N) (built-in benchmark program) =="
    for i in 1 2 3; do
        t0=$(date +%s.%N)
        "$MONKEY_BIN" -engine vm >/dev/null
        t1=$(date +%s.%N)
        echo "  run $i: $(awk "BEGIN{printf \"%.3fs\", $t1-$t0}")"
    done
fi

if [ -n "$TENGO_BIN" ] && [ -x "$TENGO_BIN" ]; then
    cat > /tmp/fib-$N.tengo <<PROG
fib := func(n) {
	if n < 2 { return n }
	return fib(n-1) + fib(n-2)
}
fib($N)
PROG
    echo "== tengo: fib($N) =="
    for i in 1 2 3; do
        t0=$(date +%s.%N)
        "$TENGO_BIN" /tmp/fib-$N.tengo >/dev/null
        t1=$(date +%s.%N)
        echo "  run $i: $(awk "BEGIN{printf \"%.3fs\", $t1-$t0}")"
    done
fi
