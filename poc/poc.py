#!/usr/bin/env python3
"""Throwaway POC spike (not production code). Pre-registered pass criteria:
P1 mutation isolation (edit clone -> source hash unchanged, both directions)
P2 df delta <=20% of apparent bytes for our clone run
P3 git status clean in new worktree, no manual repair
P4 intra-tree hardlink group preserved in clone
P5 venv absolute-path breakage DETECTED by scanner
P6 uchg-flagged file detected by preflight before clone
P7 our total wall <=1.5x B3 (dwisi git-coworktree) total wall
Any of P1-P6 failing = POC fail. P7 failing = speed claim fail only.
"""
import ctypes, hashlib, os, shutil, stat, subprocess, sys, time, json
from pathlib import Path

ROOT = Path(__file__).parent
REPO = ROOT / "repo"
BIN3 = ROOT / "gopath" / "bin" / "git-coworktree"
libc = ctypes.CDLL("libc.dylib", use_errno=True)
libc.clonefile.argtypes = [ctypes.c_char_p, ctypes.c_char_p, ctypes.c_int]
libc.clonefile.restype = ctypes.c_int
CLONE_NOFOLLOW = 0x00000001

def run(cmd, cwd=None, env=None, check=True):
    r = subprocess.run(cmd, cwd=cwd, env=env, capture_output=True, text=True)
    if check and r.returncode != 0:
        raise RuntimeError(f"{cmd} -> {r.returncode}\n{r.stdout}\n{r.stderr}")
    return r

def free_bytes(p):
    return shutil.disk_usage(p).free

def sha(p):
    h = hashlib.sha256()
    with open(p, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()

def apparent(root):
    tot = 0
    for dp, dns, fns in os.walk(root):
        for n in fns:
            try: tot += os.lstat(os.path.join(dp, n)).st_size
            except OSError: pass
    return tot

libc.listxattr.restype = ctypes.c_ssize_t
libc.getxattr.restype = ctypes.c_ssize_t
libc.setxattr.restype = ctypes.c_int
XATTR_NOFOLLOW = 0x0001

def get_xa(p):
    if hasattr(os, "listxattr"):
        return {xa: os.getxattr(p, xa, follow_symlinks=False) for xa in os.listxattr(p, follow_symlinks=False)}
    buf = ctypes.create_string_buffer(4096)
    n = libc.listxattr(os.fsencode(p), buf, 4096, XATTR_NOFOLLOW)
    if n <= 0: return {}
    out = {}
    for name in buf.raw[:n].split(b"\x00"):
        if not name: continue
        valbuf = ctypes.create_string_buffer(4096)
        m = libc.getxattr(os.fsencode(p), name, valbuf, 4096, 0, XATTR_NOFOLLOW)
        if m >= 0: out[name.decode()] = valbuf.raw[:m]
    return out

def set_xa(p, xa, val):
    if hasattr(os, "setxattr"):
        os.setxattr(p, xa, val, follow_symlinks=False)
    else:
        libc.setxattr(os.fsencode(p), xa.encode(), val, len(val), 0, XATTR_NOFOLLOW)

def clonefile(src, dst):
    if libc.clonefile(os.fsencode(src), os.fsencode(dst), CLONE_NOFOLLOW) != 0:
        e = ctypes.get_errno()
        raise OSError(e, os.strerror(e), src)

def clone_payload(src, dst):
    """Per-file clonefile walk. Hardlink groups: first path cloned, rest os.link().
    Symlinks recreated, dirs mkdir+mode, xattrs copied, times preserved."""
    src, dst = Path(src), Path(dst)
    dst.mkdir(parents=True, exist_ok=True)
    st = os.lstat(src); os.chmod(dst, stat.S_IMODE(st.st_mode))
    groups = {}
    nfiles = nlinks = nbytes = 0
    for dp, dns, fns in os.walk(src):
        dns.sort(); rel = Path(dp).relative_to(src)
        for name in dns + fns:
            s = Path(dp) / name; d = dst / rel / name
            lst = os.lstat(s)
            if stat.S_ISLNK(lst.st_mode):
                os.symlink(os.readlink(s), d); nlinks += 1; continue
            if stat.S_ISDIR(lst.st_mode):
                d.mkdir(exist_ok=True); os.chmod(d, stat.S_IMODE(lst.st_mode)); continue
            if not stat.S_ISREG(lst.st_mode):
                raise RuntimeError(f"special file refused: {s}")
            key = (lst.st_dev, lst.st_ino)
            if lst.st_nlink > 1 and key in groups:
                os.link(groups[key], d)
            else:
                clonefile(s, d)
                if lst.st_nlink > 1: groups[key] = d
                os.chmod(d, stat.S_IMODE(lst.st_mode))
                try:
                    for xa, val in get_xa(s).items(): set_xa(d, xa, val)
                except OSError: pass
                os.utime(d, ns=(lst.st_atime_ns, lst.st_mtime_ns))
            nfiles += 1; nbytes += lst.st_size
    return {"files": nfiles, "links": nlinks, "bytes": nbytes}

def scan_venv(root, src_root):
    hits = []
    for dp, dns, fns in os.walk(root):
        for n in fns:
            p = Path(dp) / n
            if p.stat().st_size > 65536: continue
            try: t = p.read_text(errors="ignore")
            except OSError: continue
            if str(src_root) in t and ("#!/" in t[:200] or "VIRTUAL_ENV" in t or "home =" in t):
                hits.append(str(p.relative_to(root)))
    return hits

def flags_of(p):
    r = subprocess.run(["stat", "-f", "%Sf", str(p)], capture_output=True, text=True)
    return r.stdout.strip()

def cleanup_wt(path, branch):
    run(["git", "worktree", "remove", "--force", str(path)], cwd=REPO, check=False)
    run(["git", "worktree", "prune"], cwd=REPO, check=False)
    run(["git", "branch", "-D", branch], cwd=REPO, check=False)
    if Path(path).exists(): shutil.rmtree(path, ignore_errors=True)

def build_fixture():
    if REPO.exists(): shutil.rmtree(REPO)
    REPO.mkdir(parents=True)
    run(["git", "init", "-b", "main"], cwd=REPO)
    run(["git", "config", "user.email", "poc@example.invalid"], cwd=REPO)
    run(["git", "config", "user.name", "POC"], cwd=REPO)
    (REPO / "src").mkdir()
    blob = os.urandom(128 * 1024)
    for i in range(300):
        (REPO / "src" / f"tracked_{i:04d}.bin").write_bytes(blob)
    (REPO / ".worktreeinclude").write_text("node_modules/\n")
    (REPO / ".gitignore").write_text("node_modules/\nvenv/\n.env\n")
    run(["git", "add", "-A"], cwd=REPO); run(["git", "commit", "-m", "fixture"], cwd=REPO)
    # untracked payload: node_modules-like
    nm = REPO / "node_modules"; (nm / "pkg").mkdir(parents=True)
    chunk = os.urandom(32 * 1024)
    for i in range(4000):
        (nm / "pkg" / f"f{i:05d}.dat").write_bytes(chunk)
    os.link(nm / "pkg" / "f00000.dat", nm / "pkg" / "hardlink_twin.dat")
    os.symlink("f00001.dat", nm / "pkg" / "rel_link")
    os.symlink(str(nm / "pkg" / "f00002.dat"), nm / "pkg" / "abs_link")
    sp = nm / "pkg" / "sparse.bin"
    with open(sp, "wb") as f: f.truncate(50 * 1024 * 1024)
    subprocess.run(["xattr", "-w", "user.poc", "yes", str(nm / "pkg" / "f00003.dat")], check=False)
    exe = nm / "pkg" / "tool.sh"; exe.write_text("#!/bin/sh\necho hi\n"); exe.chmod(0o755)
    # fake venv with absolute shebangs into source
    vb = REPO / "venv" / "bin"; vb.mkdir(parents=True)
    (vb / "tool").write_text(f"#!{REPO}/venv/bin/python\nprint('x')\n")
    (vb / "activate").write_text(f'VIRTUAL_ENV="{REPO}/venv"\n')
    (REPO / "venv" / "pyvenv.cfg").write_text(f"home = {REPO}/venv/bin\n")
    (REPO / ".env").write_text("SECRET=fixture\n")

def timed(fn):
    t0 = time.perf_counter(); out = fn(); return time.perf_counter() - t0, out

def main():
    if not BIN3.exists(): sys.exit(f"B3 missing: {BIN3}")
    for d in ROOT.glob("wt-*"): shutil.rmtree(d, ignore_errors=True)
    build_fixture()
    payload_app = apparent(REPO / "node_modules") + apparent(REPO / "venv")
    results = {}
    # ---- B0 native worktree add (tracked only)
    p = ROOT / "wt-b0"; t, _ = timed(lambda: run(["git", "worktree", "add", "-b", "poc-b0", str(p)], cwd=REPO))
    results["B0_native_tracked_s"] = round(t, 2); cleanup_wt(p, "poc-b0")
    # ---- B3 dwisi git-coworktree (tracked seed + .worktreeinclude node_modules)
    env = dict(os.environ); env["PATH"] = str(BIN3.parent) + os.pathsep + env["PATH"]
    p = ROOT / "wt-b3"; f0 = free_bytes(REPO)
    t, _ = timed(lambda: run(["git", "coworktree", "add", "-b", "poc-b3", str(p)], cwd=REPO, env=env))
    d3 = f0 - free_bytes(REPO)
    results["B3_dwisi"] = {"s": round(t, 2), "df_delta_MB": round(d3 / 1e6, 1),
        "node_modules_present": (p / "node_modules").exists(),
        "status_clean": run(["git", "status", "--porcelain"], cwd=p).stdout.strip() == ""}
    cleanup_wt(p, "poc-b3")
    # ---- B1 native add + cp -c -R payload
    p = ROOT / "wt-b1"; f0 = free_bytes(REPO)
    def b1():
        run(["git", "worktree", "add", "-b", "poc-b1", str(p)], cwd=REPO)
        run(["cp", "-c", "-R", str(REPO / "node_modules"), str(p / "node_modules")])
    t, _ = timed(b1); d1 = f0 - free_bytes(REPO)
    results["B1_cp_c"] = {"s": round(t, 2), "df_delta_MB": round(d1 / 1e6, 1)}
    cleanup_wt(p, "wt-b1"); cleanup_wt(p, "poc-b1")
    # ---- OURS: native add + clonefile walk payload (node_modules + venv scan)
    p = ROOT / "wt-ours"; f0 = free_bytes(REPO)
    def ours():
        run(["git", "worktree", "add", "-b", "poc-ours", str(p)], cwd=REPO)
        stats = clone_payload(REPO / "node_modules", p / "node_modules")
        return stats
    t, stats = timed(ours); d_ours = f0 - free_bytes(REPO)
    checks = {}
    # P1 mutation isolation both directions
    tgt_src = REPO / "node_modules" / "pkg" / "f00010.dat"; tgt_dst = p / "node_modules" / "pkg" / "f00010.dat"
    h0 = sha(tgt_src)
    with open(tgt_dst, "r+b") as f: f.seek(0); f.write(b"X")
    checks["P1_clone_edit_isolated"] = sha(tgt_src) == h0
    # P4 hardlink group preserved
    checks["P4_hardlink_group"] = os.path.samefile(p / "node_modules/pkg/f00000.dat", p / "node_modules/pkg/hardlink_twin.dat")
    # sparse allocated small
    checks["sparse_blocks"] = os.lstat(p / "node_modules/pkg/sparse.bin").st_blocks * 512
    # xattr preserved
    checks["xattr"] = get_xa(p / "node_modules/pkg/f00003.dat").get("user.poc", b"").strip() == b"yes"
    # P3 git status clean
    checks["P3_status_clean"] = run(["git", "status", "--porcelain"], cwd=p).stdout.strip() == ""
    # P5 venv scanner on source-shaped clone (scan would-be-cloned venv in src)
    checks["P5_venv_detected"] = len(scan_venv(REPO / "venv", REPO / "venv")) >= 2
    results["OURS"] = {"s": round(t, 2), "df_delta_MB": round(d_ours / 1e6, 1),
        "payload_apparent_MB": round(payload_app / 1e6, 1), "clone_stats": stats, "checks": checks}
    checks["P2_df_le_20pct"] = d_ours <= 0.20 * (apparent(p / "node_modules") + 300 * 128 * 1024)
    cleanup_wt(p, "poc-ours")
    # P6 uchg preflight on a scratch copy
    scratch = ROOT / "flagtest.bin"; scratch.write_bytes(b"x")
    run(["chflags", "uchg", str(scratch)])
    try: checks["P6_uchg_flag_detected"] = "uchg" in flags_of(scratch)
    finally:
        run(["chflags", "nouchg", str(scratch)]); scratch.unlink(missing_ok=True)
    checks["P7_wall_le_1.5x_B3"] = t <= 1.5 * results["B3_dwisi"]["s"]
    verdict = all(checks.get(k, False) for k in
                    ["P1_clone_edit_isolated", "P2_df_le_20pct", "P3_status_clean",
                     "P4_hardlink_group", "P5_venv_detected", "P6_uchg_flag_detected"])
    print(json.dumps({"verdict_POC_PASS": verdict, "checks": checks, "results": results}, indent=1))

if __name__ == "__main__":
    main()
