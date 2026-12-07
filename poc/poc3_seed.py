#!/usr/bin/env python3
"""Clean-room seeding POC (spike): derive git plumbing sequence ourselves.
Steps: locked --no-checkout worktree -> clonefile tracked unmodified files
-> update-index --really-refresh -> reset --hard -> unlock. Measure wall/df,
check status clean. No incumbent source involved."""
import ctypes, json, os, shutil, subprocess, time
from pathlib import Path

ROOT = Path(__file__).parent
REPO = ROOT / "repo"
DST = ROOT / "wt-seed3"
libc = ctypes.CDLL("libc.dylib", use_errno=True)
libc.clonefile.argtypes = [ctypes.c_char_p, ctypes.c_char_p, ctypes.c_int]
libc.clonefile.restype = ctypes.c_int

def run(cmd, cwd, check=True):
    t0 = time.perf_counter()
    r = subprocess.run(cmd, cwd=cwd, capture_output=True, text=True)
    dt = time.perf_counter() - t0
    if check and r.returncode != 0:
        raise RuntimeError(f"{cmd}\n{r.stdout}\n{r.stderr}")
    return r, dt

def freeb(p): return shutil.disk_usage(p).free

def cleanup():
    run(["git", "worktree", "remove", "--force", str(DST)], REPO, check=False)
    run(["git", "worktree", "unlock", str(DST)], REPO, check=False)
    run(["git", "worktree", "prune"], REPO, check=False)
    run(["git", "branch", "-D", "poc-seed3"], REPO, check=False)
    if DST.exists(): shutil.rmtree(DST, ignore_errors=True)

def main():
    cleanup()
    steps = {}
    f0 = freeb(REPO); wall0 = time.perf_counter()
    # 1. locked no-checkout worktree
    r, dt = run(["git", "worktree", "add", "--no-checkout", "--lock", "-b", "poc-seed3", str(DST), "HEAD"], REPO)
    steps["create_locked_nocheckout_s"] = round(dt, 3)
    steps["dst_entries_after_create"] = sorted(os.listdir(DST)) if DST.exists() else []
    admin = REPO / ".git" / "worktrees"
    steps["admin_dirs"] = sorted(os.listdir(admin)) if admin.exists() else []
    locked = [str(p.relative_to(admin)) for p in admin.rglob("locked")] if admin.exists() else []
    steps["locked_files"] = locked
    steps["index_exists"] = (DST / ".git").exists()
    gitfile = (DST / ".git").read_text().strip() if (DST / ".git").is_file() else ""
    steps["gitfile"] = gitfile
    # 1b. no-checkout leaves no index: populate it from HEAD ourselves
    r, dt = run(["git", "read-tree", "HEAD"], DST)
    steps["read_tree_s"] = round(dt, 3)
    # 2. clone tracked unmodified files from main worktree
    lst, _ = run(["git", "ls-files"], REPO)
    files = lst.stdout.splitlines()
    dirty_src = run(["git", "status", "--porcelain"], REPO)[0].stdout
    dirty = {ln[3:] for ln in dirty_src.splitlines() if len(ln) > 3}
    t0 = time.perf_counter(); cloned = skipped = 0
    for rel in files:
        s = REPO / rel; d = DST / rel
        if rel in dirty or not s.is_file() or s.is_symlink():
            skipped += 1; continue
        d.parent.mkdir(parents=True, exist_ok=True)
        if libc.clonefile(os.fsencode(s), os.fsencode(d), 1) != 0:
            raise OSError(ctypes.get_errno(), f"clonefile {rel}")
        cloned += 1
    steps["seed_clone_s"] = round(time.perf_counter() - t0, 3)
    steps["cloned"] = cloned; steps["skipped"] = skipped
    # 3. record index stat via refresh, 4. reset fills rest
    r, dt = run(["git", "update-index", "--really-refresh"], DST, check=False)
    steps["refresh_s"] = round(dt, 3); steps["refresh_rc"] = r.returncode
    r, dt = run(["git", "reset", "--hard", "HEAD"], DST)
    steps["reset_s"] = round(dt, 3)
    st = run(["git", "status", "--porcelain"], DST)[0].stdout.strip()
    steps["status_clean_after_reset"] = st == ""
    steps["status_out"] = st[:300]
    # 5. unlock then remove
    r, dt = run(["git", "worktree", "unlock", str(DST)], REPO, check=False)
    steps["unlock_rc"] = r.returncode
    steps["df_delta_MB_before_remove"] = round((f0 - freeb(REPO)) / 1e6, 1)
    steps["total_wall_s"] = round(time.perf_counter() - wall0, 3)
    cleanup()
    print(json.dumps(steps, indent=1))

if __name__ == "__main__":
    main()
