#!/usr/bin/env python3
"""Bake-off runner: Go vs Rust clone/hash primitives on POC fixture payload."""
import json, os, shutil, statistics, subprocess, time
from pathlib import Path

ROOT = Path(__file__).parent
SRC = ROOT.parent / "repo" / "node_modules"
GO = ROOT / "go" / "bakeoff-go"
RS = ROOT / "rust" / "bakeoff-rust"
ENV = dict(os.environ, GOPATH=str(ROOT.parent / "gopath"), GOPROXY="off", GOSUMDB="off", GOFLAGS="-mod=mod")

def build():
    subprocess.run(["go", "mod", "init", "bakeoff"], cwd=ROOT / "go", env=ENV, capture_output=True)
    subprocess.run(["go", "mod", "edit", "-require=golang.org/x/sys@v0.50.0"], cwd=ROOT / "go", env=ENV, check=True)
    subprocess.run(["go", "build", "-o", "bakeoff-go", "."], cwd=ROOT / "go", env=ENV, check=True)
    subprocess.run(["rustc", "-O", "-o", "bakeoff-rust", "main.rs"], cwd=ROOT / "rust", check=True)

def timed_run(binary, mode, dst=None):
    args = [str(binary), mode, str(SRC)] + ([str(dst)] if dst else [])
    t0 = time.perf_counter()
    r = subprocess.run(args, capture_output=True, text=True)
    dt = time.perf_counter() - t0
    if r.returncode != 0:
        raise RuntimeError(f"{binary} {mode}: {r.stdout}\n{r.stderr}")
    ms = [l for l in r.stdout.splitlines() if l.startswith("elapsed_ms=")]
    return round(dt * 1000), (ms[0] if ms else ""), r.stdout.strip().splitlines()[-2] if mode=="hash" else ""

def bench(binary, label):
    out = {}
    for mode in ["dirclone", "walkclone", "hash"]:
        times = []
        for i in range(3):
            dst = ROOT / f"dst-{label}-{mode}-{i}"
            if dst.exists(): shutil.rmtree(dst)
            wall, internal, extra = timed_run(binary, mode, None if mode == "hash" else dst)
            times.append(wall)
            if dst.exists(): shutil.rmtree(dst)
        out[mode] = {"median_wall_ms": int(statistics.median(times)), "runs": times}
    return out

if __name__ == "__main__":
    build()
    res = {"go": bench(GO, "go"), "rust": bench(RS, "rust")}
    print(json.dumps(res, indent=1))
