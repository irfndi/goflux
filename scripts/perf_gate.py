#!/usr/bin/env python3
"""Benchmark regression gate for ./pkg/indicators.

Why this replaces compare_benchmarks.py + check_regression.py: the old gate ran
one `go test -bench` pass per tree, sequentially, and failed if ANY single
benchmark's mean of 3 samples exceeded the threshold. Measured on bit-identical
sources that rule failed 10/10 rounds (deltas up to +123%), because it compared
two processes started minutes apart and then applied a per-benchmark test to 77
benchmarks at once. Two changes, both measured rather than guessed:

1. Interleave. Base and head are measured alternately in the same job, on the
   same runner, so machine drift lands on both sides instead of on one.
2. Score the suite. A change is a regression when the suite-wide median ratio
   exceeds --threshold (the signal), or when a single benchmark exceeds
   --high-bar (a real, large regression that no amount of noise reaches).
   Per-benchmark ratios are taken on the MINIMUM sample (least-noise estimator),
   not the mean.

A/A false-positive rate of this rule on identical sources: see the numbers in
docs/ or the PR that introduced it; a gate that is not quiet on A/A is broken.
"""

import argparse
import os
import re
import statistics
import subprocess
import sys
import tempfile

BENCH_RE = re.compile(
    r"^Benchmark(\S+?)-\d+\s+(\d+)\s+([\d.]+)\s+ns/op(?:\s+([\d.]+)\s+B/op)?"
)


def parse_samples(path):
    """Collect every ns/op sample per benchmark name."""
    samples = {}
    with open(path, "r", errors="replace") as fh:
        for line in fh:
            match = BENCH_RE.match(line)
            if match:
                samples.setdefault(match.group(1), []).append(float(match.group(3)))
    return samples


def run_suite(tree, out_path, benchtime, count):
    cmd = [
        "go",
        "test",
        "-run",
        "^$",
        "-bench=.",
        "-benchmem",
        f"-benchtime={benchtime}",
        f"-count={count}",
        "./pkg/indicators/...",
    ]
    with open(out_path, "w") as out:
        proc = subprocess.run(cmd, cwd=tree, stdout=out, stderr=subprocess.STDOUT)
    if proc.returncode != 0:
        sys.stderr.write(f"benchmark run failed in {tree} (see {out_path})\n")
        sys.exit(2)
    return parse_samples(out_path)


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("head", help="tree containing the change")
    ap.add_argument("base", help="tree to compare against")
    ap.add_argument("--benchtime", default="300ms")
    ap.add_argument("--count", type=int, default=3)
    ap.add_argument("--rounds", type=int, default=2, help="interleaved rounds per side")
    ap.add_argument("--threshold", type=float, default=0.25, help="suite-median limit")
    ap.add_argument("--high-bar", type=float, default=1.5, help="single-benchmark limit")
    ap.add_argument("--verbose", action="store_true")
    args = ap.parse_args()

    head_samples, base_samples = {}, {}
    with tempfile.TemporaryDirectory() as tmp:
        for rnd in range(1, args.rounds + 1):
            # Alternate which side runs first so a monotonic drift (thermal,
            # noisy neighbour) cannot favour either tree.
            order = (
                [("head", args.head, head_samples), ("base", args.base, base_samples)]
                if rnd % 2
                else [("base", args.base, base_samples), ("head", args.head, head_samples)]
            )
            for label, tree, acc in order:
                out = os.path.join(tmp, f"{label}_{rnd}.txt")
                print(f"round {rnd}: measuring {label} ({tree})", flush=True)
                for name, vals in run_suite(
                    tree, out, args.benchtime, args.count
                ).items():
                    acc.setdefault(name, []).extend(vals)

    common = sorted(set(head_samples) & set(base_samples))
    if not common:
        print("Error: no benchmark present in both runs")
        return 2

    ratios = []
    rows = []
    for name in common:
        head_min = min(head_samples[name])
        base_min = min(base_samples[name])
        if base_min <= 0:
            continue
        ratio = head_min / base_min
        ratios.append(ratio)
        rows.append((ratio, name, head_min, base_min, len(head_samples[name])))
    rows.sort(reverse=True)
    suite_median = statistics.median(ratios)

    print()
    print(f"Performance Comparison — {len(rows)} benchmarks, "
          f"min of {args.count * args.rounds} samples each, interleaved over "
          f"{args.rounds} rounds")
    print(f"  suite median    limit +{args.threshold * 100:.0f}%")
    print(f"  single benchmark limit +{args.high_bar * 100:.0f}%")
    print()
    print(f"{'Benchmark':<34}{'head ns/op':>12}{'base ns/op':>12}{'change':>10}")
    print("-" * 68)
    for ratio, name, head_min, base_min, _ in rows[: -1 if args.verbose else 15]:
        print(f"{name:<34}{head_min:>12.1f}{base_min:>12.1f}{(ratio - 1) * 100:>9.1f}%")

    over_suite = suite_median > 1 + args.threshold
    hot = [row for row in rows if row[0] > 1 + args.high_bar]

    print()
    print(f"suite median ratio: {suite_median:.3f}  "
          f"({'OVER' if over_suite else 'within'} +{args.threshold * 100:.0f}% limit)")
    if hot:
        print(f"benchmarks over +{args.high_bar * 100:.0f}%: {len(hot)}")
        for ratio, name, head_min, base_min, n in hot:
            print(f"  {name}: {head_min:.1f} vs {base_min:.1f} ns/op "
                  f"({(ratio - 1) * 100:+.1f}%, n={n})")

    if over_suite or hot:
        print()
        print("REGRESSION: performance gate failed")
        return 1
    print("OK: no regression")
    return 0


if __name__ == "__main__":
    sys.exit(main())
