#!/usr/bin/env bash
set -u
bin="${SMOKE_BIN:?SMOKE_BIN required}"
work_parent="${SMOKE_WORK:?SMOKE_WORK required}"
failed=0
case_failed=0
case_name=""
normalize() {
  p="$1"
  if command -v cygpath >/dev/null 2>&1; then
    case "$p" in
      [A-Za-z]:*|*\\*) p="$(cygpath -u "$p")" ;;
    esac
  fi
  printf '%s' "$p"
}
bin="$(normalize "$bin")"
work_parent="$(normalize "$work_parent")"
[ -x "$bin" ] || { echo "FAIL windows-ntfs: binary not executable: $bin"; exit 1; }
command -v git >/dev/null 2>&1 || { echo "FAIL windows-ntfs: git not found"; exit 1; }
command -v powershell.exe >/dev/null 2>&1 || { echo "FAIL windows-ntfs: powershell.exe not found"; exit 1; }
command -v cygpath >/dev/null 2>&1 || { echo "FAIL windows-ntfs: cygpath not found"; exit 1; }
git config --global core.longpaths true || { echo "FAIL windows-ntfs: cannot set global core.longpaths"; exit 1; }
echo "git global core.longpaths=true set"
bin_dir="$(cd "$(dirname "$bin")" && pwd)"
export PATH="$bin_dir:$(cygpath -m "$bin_dir"):$PATH"
mkdir -p "$work_parent/ps" || { echo "FAIL windows-ntfs: cannot create work dirs"; exit 1; }
ps_dir="$work_parent/ps"
cat >"$ps_dir/acl-deny.ps1" <<'PS_EOF'
param([string]$Path)
$user = [System.Security.Principal.WindowsIdentity]::GetCurrent().Name
$acl = Get-Acl -LiteralPath $Path
$rule = New-Object System.Security.AccessControl.FileSystemAccessRule($user, 'Read', 'Deny')
$acl.AddAccessRule($rule)
Set-Acl -LiteralPath $Path -AclObject $acl
Write-Output "user=$user"
Write-Output (Get-Acl -LiteralPath $Path).Sddl
PS_EOF
cat >"$ps_dir/acl-reset.ps1" <<'PS_EOF'
param([string]$Path)
$user = [System.Security.Principal.WindowsIdentity]::GetCurrent().Name
$acl = Get-Acl -LiteralPath $Path
$rules = $acl.Access | Where-Object { $_.IdentityReference.Value -eq $user -and $_.AccessControlType -eq 'Deny' }
foreach ($r in $rules) { $acl.RemoveAccessRule($r) | Out-Null }
Set-Acl -LiteralPath $Path -AclObject $acl
Write-Output "reset done user=$user"
PS_EOF
cat >"$ps_dir/is-readonly.ps1" <<'PS_EOF'
param([string]$Path)
Write-Output (Get-Item -LiteralPath $Path).IsReadOnly
PS_EOF
cat >"$ps_dir/sddl.ps1" <<'PS_EOF'
param([string]$Path)
Write-Output (Get-Acl -LiteralPath $Path).Sddl
PS_EOF
cat >"$ps_dir/mkdir-long.ps1" <<'PS_EOF'
param([string]$Path)
$ErrorActionPreference = 'Stop'
$p = $Path
while ($p.StartsWith('\\?\')) { $p = $p.Substring(4) }
$full = '\\?\' + $p
New-Item -ItemType Directory -Force -Path $full | Out-Null
if (-not [System.IO.Directory]::Exists($full)) { throw "mkdir-long verification failed: $full" }
Write-Output "ok"
PS_EOF
cat >"$ps_dir/write-long.ps1" <<'PS_EOF'
param([string]$Path, [string]$Content)
$ErrorActionPreference = 'Stop'
$p = $Path
while ($p.StartsWith('\\?\')) { $p = $p.Substring(4) }
$full = '\\?\' + $p
[System.IO.File]::WriteAllText($full, $Content)
if (-not [System.IO.File]::Exists($full)) { throw "write-long verification failed: $full" }
Write-Output "ok"
PS_EOF
cat >"$ps_dir/mklink.ps1" <<'PS_EOF'
param([string]$Path, [string]$Target)
$ErrorActionPreference = 'Stop'
[System.IO.File]::CreateSymbolicLink($Path, $Target) | Out-Null
$i = Get-Item -LiteralPath $Path
Write-Output ("link:" + $i.LinkType + ":" + $i.Target)
PS_EOF
cat >"$ps_dir/linkinfo.ps1" <<'PS_EOF'
param([string]$Path)
$i = Get-Item -LiteralPath $Path -ErrorAction SilentlyContinue
if (-not $i) { Write-Output "missing"; exit 0 }
if ($i.LinkType) { Write-Output ("link:" + $i.LinkType + ":" + $i.Target) } else { Write-Output "file" }
PS_EOF
cat >"$ps_dir/env-info.ps1" <<'PS_EOF'
param()
$id = [System.Security.Principal.WindowsIdentity]::GetCurrent()
$p = New-Object Security.Principal.WindowsPrincipal($id)
Write-Output ("user=" + $id.Name + " isAdmin=" + $p.IsInRole([System.Security.Principal.WindowsBuiltInRole]::Administrator))
$cv = Get-ItemProperty -LiteralPath 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion' -ErrorAction SilentlyContinue
if ($cv) {
  Write-Output ("build=" + $cv.CurrentBuild + "." + $cv.UBR + " display=" + $cv.DisplayVersion + " product=" + $cv.ProductName)
} else {
  Write-Output "build=unavailable"
}
Write-Output ("os=" + [Environment]::OSVersion.VersionString)
$privs = & whoami.exe /priv 2>&1
foreach ($line in $privs) {
  if ($line -match 'SeCreateSymbolicLinkPrivilege|SeDebugPrivilege|SeBackupPrivilege|SeRestorePrivilege|SeTakeOwnershipPrivilege') {
    Write-Output ("priv=" + $line.Trim())
  }
}
PS_EOF
cat >"$ps_dir/mkjunction.ps1" <<'PS_EOF'
param([string]$Path, [string]$Target)
$ErrorActionPreference = 'Stop'
if (-not [System.IO.Directory]::Exists($Target)) {
  throw "junction target is not a directory: $Target"
}
if (Test-Path -LiteralPath $Path) {
  throw "junction path already exists: $Path"
}
$i = New-Item -ItemType Junction -Path $Path -Target $Target -ErrorAction Stop
Write-Output ("junction:" + $i.Target)
PS_EOF
cat >"$ps_dir/reparse-info.ps1" <<'PS_EOF'
param([string]$Path)
$i = Get-Item -LiteralPath $Path -Force -ErrorAction SilentlyContinue
if (-not $i) { Write-Output "missing"; return }
$attrs = [System.IO.File]::GetAttributes($Path)
if (($attrs -band [System.IO.FileAttributes]::ReparsePoint) -ne 0 -or $i.LinkType) {
  Write-Output ("reparse:" + [string]$i.LinkType + ":" + [string]$i.Target)
} elseif ($i.PSIsContainer) {
  Write-Output "dir"
} else {
  Write-Output "file"
}
PS_EOF
cat >"$ps_dir/exact-names.ps1" <<'PS_EOF'
param([string]$Path)
$ErrorActionPreference = 'Stop'
foreach ($entry in [System.IO.Directory]::GetFileSystemEntries($Path)) {
  Write-Output ([System.IO.Path]::GetFileName($entry))
}
PS_EOF
cat >"$ps_dir/exists-long.ps1" <<'PS_EOF'
param([string]$Path)
$p = $Path
while ($p.StartsWith('\\?\')) { $p = $p.Substring(4) }
$full = '\\?\' + $p
if ([System.IO.Directory]::Exists($full)) {
  Write-Output "dir"
} elseif ([System.IO.File]::Exists($full)) {
  Write-Output "file"
} else {
  Write-Output "missing"
}
PS_EOF
pass_case() {
  echo "CASE $case_name: PASS $*"
}
fail_case() {
  echo "CASE $case_name: FAIL $*"
  failed=1
  case_failed=1
}
winpath() {
  cygpath -w "$1"
}
run_ps() {
  f="$1"
  shift
  powershell.exe -NoProfile -ExecutionPolicy Bypass -File "$f" "$@"
}
init_repo() {
  d="$1"
  mkdir -p "$d" || return 1
  git -c core.longpaths=true init -q -b main "$d" || return 1
  git -C "$d" config user.email ntfs@example.invalid
  git -C "$d" config user.name NTFS
  git -C "$d" config core.autocrlf false
  git -C "$d" config core.longpaths true
}
run_add() {
  repo="$1"
  wt="$2"
  branch="$3"
  shift 3
  ADD_OUT_FILE="$work_parent/add-stdout.txt"
  ADD_ERR_FILE="$work_parent/add-stderr.txt"
  (cd "$repo" && git coworktree add "$@" -b "$branch" "$wt") >"$ADD_OUT_FILE" 2>"$ADD_ERR_FILE"
  ADD_EXIT=$?
  ADD_OUT="$(cat "$ADD_OUT_FILE")"
  echo "add branch=$branch exit=$ADD_EXIT stdout: $ADD_OUT"
  if [ -s "$ADD_ERR_FILE" ]; then
    echo "add stderr:"
    cat "$ADD_ERR_FILE"
  fi
}
is_registered() {
  repo="$1"
  wt="$2"
  target="$(cygpath -m "$wt")"
  list="$(git -C "$repo" worktree list --porcelain 2>/dev/null)"
  case "$list" in
    *"worktree $target"*) return 0 ;;
    *) return 1 ;;
  esac
}
check_clean() {
  d="$1"
  shift
  st="$(git -C "$d" status --porcelain "$@" 2>/dev/null)"
  [ -z "$st" ]
}
refused_clean() {
  repo="$1"
  wt="$2"
  [ "$ADD_EXIT" -ne 0 ] || return 1
  case "$ADD_OUT" in
    *"(refused)"*) ;;
    *) return 1 ;;
  esac
  if is_registered "$repo" "$wt"; then
    return 1
  fi
  check_clean "$repo" || return 1
  return 0
}
echo "windows-ntfs start"
echo "go: $(go version 2>&1)"
echo "git: $(git --version 2>&1)"
echo "os: $(powershell.exe -NoProfile -Command '[Environment]::OSVersion.VersionString' 2>&1)"
letter="$(printf '%s' "$(winpath "$work_parent")" | cut -c1)"
work_volume_fs="$(powershell.exe -NoProfile -Command "(Get-Volume -DriveLetter '$letter' -ErrorAction SilentlyContinue).FileSystemType" 2>&1 | tr -d '\r')"
echo "work volume drive=$letter fs=$work_volume_fs"
echo "windows environment:"
run_ps "$ps_dir/env-info.ps1"
echo "binary: $bin"
case_name=longpath
case_failed=0
rel=""
i=1
while [ "$i" -le 8 ]; do
  rel="${rel}aaaaaaaaaaaaaaaaaaaaaaaaaaaaaa$(printf '%02d' "$i")/"
  i=$((i + 1))
done
lp_repo="$work_parent/longpath/repo"
lp_wt="$work_parent/longpath/wt-long"
lp_file="$lp_repo/${rel}deep.txt"
lp_dest="$lp_wt/${rel}deep.txt"
if init_repo "$lp_repo"; then
  mkdir_out="$(run_ps "$ps_dir/mkdir-long.ps1" "$(winpath "$lp_repo/$rel")")"
  echo "longpath mkdir-long: $mkdir_out"
  len_file=${#lp_file}
  len_dest=${#lp_dest}
  echo "longpath fixture file path len=$len_file dest len=$len_dest"
  if [ "$mkdir_out" != ok ]; then
    fail_case "cannot create deep directory path via PowerShell"
  elif [ "$len_file" -le 260 ] || [ "$len_dest" -le 260 ]; then
    fail_case "fixture path length not over 260"
  else
    write_out="$(run_ps "$ps_dir/write-long.ps1" "$(winpath "$lp_file")" deep)"
    echo "longpath write-long: $write_out"
    if [ "$write_out" != ok ]; then
      fail_case "cannot write deep fixture file via PowerShell (write-long exit or output wrong)"
    elif [ ! -f "$lp_file" ]; then
      fail_case "deep fixture file missing after write-long"
    else
      git -C "$lp_repo" add -- "$lp_file" >"$work_parent/longpath-add.out" 2>"$work_parent/longpath-add.err"
      if [ $? -ne 0 ]; then
        cat "$work_parent/longpath-add.err"
        fail_case "fixture git add failed"
      fi
      echo "longpath status after add:"
      git -C "$lp_repo" status --porcelain
      git -C "$lp_repo" commit -q -m init >"$work_parent/longpath-commit.out" 2>"$work_parent/longpath-commit.err"
      if [ $? -ne 0 ]; then
        cat "$work_parent/longpath-commit.out"
        cat "$work_parent/longpath-commit.err"
        fail_case "fixture commit failed"
      fi
      if [ "$case_failed" = 0 ]; then
        run_add "$lp_repo" "$lp_wt" longsmoke
        if [ "$ADD_EXIT" -eq 0 ]; then
          case "$ADD_OUT" in
            "(reflinked)"*|"(full copy)"*)
              if [ "$(cat "$lp_dest" 2>/dev/null)" = deep ] && check_clean "$lp_wt"; then
                pass_case "success stdout=$ADD_OUT"
              else
                fail_case "success exit but dest content or status wrong"
              fi
              ;;
            *) fail_case "success exit but unexpected stdout: $ADD_OUT" ;;
          esac
        elif refused_clean "$lp_repo" "$lp_wt"; then
          pass_case "correct refusal exit=$ADD_EXIT stdout=$ADD_OUT"
        else
          fail_case "unexpected outcome exit=$ADD_EXIT stdout=$ADD_OUT"
        fi
      fi
    fi
  fi
else
  fail_case "cannot init repo"
fi
case_name=acl-readonly
case_failed=0
aclr_repo="$work_parent/acl-ro/repo"
aclr_wt="$work_parent/acl-ro/wt-aclro"
if init_repo "$aclr_repo"; then
  printf 'plain\n' >"$aclr_repo/plain.txt"
  printf 'readonlydata\n' >"$aclr_repo/ro.txt"
  git -C "$aclr_repo" add . && git -C "$aclr_repo" commit -q -m init
  chmod 444 "$aclr_repo/ro.txt"
  src_ro="$(run_ps "$ps_dir/is-readonly.ps1" "$(winpath "$aclr_repo/ro.txt")")"
  echo "acl-readonly source IsReadOnly=$src_ro sddl=$(run_ps "$ps_dir/sddl.ps1" "$(winpath "$aclr_repo/ro.txt")")"
  if [ "$src_ro" != True ]; then
    fail_case "fixture chmod 444 did not set readonly attribute (got $src_ro)"
  else
    run_add "$aclr_repo" "$aclr_wt" aclsmoke
    if [ "$ADD_EXIT" -eq 0 ]; then
      dst_ro="$(run_ps "$ps_dir/is-readonly.ps1" "$(winpath "$aclr_wt/ro.txt")")"
      echo "acl-readonly dest IsReadOnly=$dst_ro sddl=$(run_ps "$ps_dir/sddl.ps1" "$(winpath "$aclr_wt/ro.txt")")"
      if [ "$dst_ro" != True ]; then
        fail_case "readonly attribute not preserved in dest (IsReadOnly=$dst_ro)"
      elif [ "$(cat "$aclr_wt/ro.txt" 2>/dev/null)" != readonlydata ]; then
        fail_case "dest ro.txt content mismatch"
      elif ! check_clean "$aclr_wt"; then
        fail_case "dest status not clean"
      else
        pass_case "success readonly preserved stdout=$ADD_OUT"
      fi
    elif refused_clean "$aclr_repo" "$aclr_wt"; then
      pass_case "correct refusal exit=$ADD_EXIT stdout=$ADD_OUT"
    else
      fail_case "unexpected outcome exit=$ADD_EXIT stdout=$ADD_OUT"
    fi
  fi
else
  fail_case "cannot init repo"
fi
case_name=acl-deny
case_failed=0
acld_repo="$work_parent/acl-deny/repo"
acld_wt="$work_parent/acl-deny/wt-acldeny"
if init_repo "$acld_repo"; then
  printf 'secretdata\n' >"$acld_repo/secret.txt"
  printf 'plain\n' >"$acld_repo/plain.txt"
  git -C "$acld_repo" add . && git -C "$acld_repo" commit -q -m init
  echo "acl-deny before: $(run_ps "$ps_dir/sddl.ps1" "$(winpath "$acld_repo/secret.txt")")"
  deny_out="$(run_ps "$ps_dir/acl-deny.ps1" "$(winpath "$acld_repo/secret.txt")")"
  echo "acl-deny apply: $deny_out"
  run_add "$acld_repo" "$acld_wt" acldenysmoke
  add_exit_saved="$ADD_EXIT"
  add_out_saved="$ADD_OUT"
  echo "acl-deny reset: $(run_ps "$ps_dir/acl-reset.ps1" "$(winpath "$acld_repo/secret.txt")")"
  ADD_EXIT="$add_exit_saved"
  ADD_OUT="$add_out_saved"
  if [ "$ADD_EXIT" -ne 0 ]; then
    if refused_clean "$acld_repo" "$acld_wt"; then
      pass_case "correct refusal on unreadable source stdout=$ADD_OUT"
    else
      fail_case "non-zero exit but not clean refusal stdout=$ADD_OUT"
    fi
  else
    case "$ADD_OUT" in
      "(reflinked)"*|"(full copy)"*)
        if [ "$(cat "$acld_wt/secret.txt" 2>/dev/null)" = secretdata ] && check_clean "$acld_wt" && check_clean "$acld_repo"; then
          pass_case "success OS allowed owner read, content correct stdout=$ADD_OUT"
        else
          fail_case "success exit but content or status wrong stdout=$ADD_OUT"
        fi
        ;;
      *) fail_case "success exit but unexpected stdout: $ADD_OUT" ;;
    esac
  fi
else
  fail_case "cannot init repo"
fi
case_name=symlink
case_failed=0
sym_repo="$work_parent/symlink/repo"
sym_wt="$work_parent/symlink/wt-sym"
if init_repo "$sym_repo"; then
  printf 'targetdata
' >"$sym_repo/target.txt"
  git -C "$sym_repo" add target.txt && git -C "$sym_repo" commit -q -m target
  blob="$(printf 'target.txt' | git -C "$sym_repo" hash-object -w --stdin)"
  git -C "$sym_repo" update-index --add --cacheinfo "120000,$blob,link.txt"
  git -C "$sym_repo" commit -q -m addlink
  git -C "$sym_repo" reset --hard -q HEAD
  echo "symlink core.symlinks=$(git -C "$sym_repo" config core.symlinks 2>/dev/null || echo unset)"
  echo "symlink source linkinfo: $(run_ps "$ps_dir/linkinfo.ps1" "$(winpath "$sym_repo/link.txt")")"
  privileged=0
  probe_out="$(run_ps "$ps_dir/mklink.ps1" "$(winpath "$sym_repo/fslink.txt")" target.txt 2>&1)"
  echo "symlink privilege probe mklink: $probe_out"
  case "$probe_out" in
    link:*)
      privileged=1
      echo "symlink creation privileged"
      rm -f "$sym_repo/fslink.txt"
      payload_out="$(run_ps "$ps_dir/mklink.ps1" "$(winpath "$sym_repo/payload-link.txt")" target.txt 2>&1)"
      echo "symlink payload-link mklink: $payload_out"
      case "$payload_out" in
        link:*) ;;
        *) fail_case "payload symlink fixture creation failed: $payload_out" ;;
      esac
      ;;
    *)
      rm -f "$sym_repo/fslink.txt"
      echo "symlink creation not privileged"
      ;;
  esac
  if [ "$case_failed" = 0 ]; then
    run_add "$sym_repo" "$sym_wt" symsmoke
    if [ "$ADD_EXIT" -ne 0 ]; then
      if [ "$privileged" = 0 ] && refused_clean "$sym_repo" "$sym_wt"; then
        pass_case "correct refusal without privilege stdout=$ADD_OUT"
      else
        fail_case "add failed exit=$ADD_EXIT privileged=$privileged stdout=$ADD_OUT"
      fi
    else
      ok=1
      dest_link="$(run_ps "$ps_dir/linkinfo.ps1" "$(winpath "$sym_wt/link.txt")")"
      echo "symlink dest linkinfo: $dest_link"
      case "$dest_link" in
        link:*:*target.txt*) ;;
        file)
          [ "$(cat "$sym_wt/link.txt" 2>/dev/null)" = target.txt ] || ok=0
          ;;
        *) ok=0 ;;
      esac
      if [ "$privileged" = 1 ]; then
        dest_payload="$(run_ps "$ps_dir/linkinfo.ps1" "$(winpath "$sym_wt/payload-link.txt")")"
        echo "symlink dest payload-linkinfo: $dest_payload"
        case "$dest_payload" in
          link:*:*target.txt*) ;;
          *) ok=0 ;;
        esac
        check_clean "$sym_wt" -uno || ok=0
      else
        check_clean "$sym_wt" || ok=0
      fi
      check_clean "$sym_repo" -uno || ok=0
      [ "$(cat "$sym_wt/target.txt" 2>/dev/null)" = targetdata ] || ok=0
      if [ "$ok" = 1 ]; then
        pass_case "success privileged=$privileged stdout=$ADD_OUT"
      else
        fail_case "success exit but dest symlink representation, content, or status wrong stdout=$ADD_OUT"
      fi
    fi
  fi
else
  fail_case "cannot init repo"
fi
case_name=case
case_failed=0
case_repo="$work_parent/case/repo"
case_wt="$work_parent/case/wt-case"
case_wt2="$work_parent/case/wt-case2"
if init_repo "$case_repo"; then
  printf 'casefile\n' >"$case_repo/ReadMe.txt"
  git -C "$case_repo" add . && git -C "$case_repo" commit -q -m init
  run_add "$case_repo" "$case_wt" casesmoke
  if [ "$ADD_EXIT" -ne 0 ]; then
    fail_case "first add failed stdout=$ADD_OUT"
  elif [ "$(cat "$case_wt/readme.txt" 2>/dev/null)" != casefile ]; then
    fail_case "case-insensitive lowercase access failed"
  elif [ "$(cat "$case_wt/README.TXT" 2>/dev/null)" != casefile ]; then
    fail_case "case-insensitive uppercase access failed"
  elif ! check_clean "$case_wt"; then
    fail_case "dest status not clean"
  else
    (cd "$case_repo" && git coworktree list) >"$work_parent/case-list-cowork.txt" 2>/dev/null
    (cd "$case_repo" && git worktree list) >"$work_parent/case-list-worktree.txt" 2>/dev/null
    cmp -s "$work_parent/case-list-cowork.txt" "$work_parent/case-list-worktree.txt" || fail_case "list differs from git worktree list"
    if [ "$case_failed" = 0 ]; then
      if git -C "$case_repo" mv -f ReadMe.txt README.txt 2>"$work_parent/case-mv.err" && git -C "$case_repo" commit -q -m renamecase; then
        run_add "$case_repo" "$case_wt2" casesmoke2
        if [ "$ADD_EXIT" -ne 0 ]; then
          fail_case "case-rename add failed stdout=$ADD_OUT"
        elif [ ! -f "$case_wt2/README.txt" ]; then
          fail_case "dest2 missing README.txt"
        elif [ "$(cat "$case_wt2/readme.txt" 2>/dev/null)" != casefile ]; then
          fail_case "dest2 lowercase access failed"
        elif ! check_clean "$case_wt2"; then
          fail_case "dest2 status not clean"
        else
          pass_case "success case-insensitive access and case-only rename clean"
        fi
      else
        cat "$work_parent/case-mv.err"
        fail_case "git mv -f case-only rename failed"
      fi
    fi
  fi
else
  fail_case "cannot init repo"
fi
case_name=reparse-junction
case_failed=0
rj_repo="$work_parent/reparse-junction/repo"
rj_wt="$work_parent/reparse-junction/wt-junction"
rj_outside="$work_parent/reparse-junction/outside"
rj_payload="$rj_repo/payload"
if init_repo "$rj_repo"; then
  mkdir -p "$rj_outside" "$rj_payload" || fail_case "cannot create junction fixture directories"
  printf 'outside-secret\n' >"$rj_outside/canary.txt"
  printf 'inside\n' >"$rj_payload/inside.txt"
  printf 'payload/\n' >"$rj_repo/.gitignore"
  printf 'payload/\n' >"$rj_repo/.worktreeinclude"
  printf 'tracked\n' >"$rj_repo/tracked.txt"
  git -C "$rj_repo" add .gitignore .worktreeinclude tracked.txt &&
    git -C "$rj_repo" commit -q -m init || fail_case "junction fixture commit failed"
  junction_out="$(run_ps "$ps_dir/mkjunction.ps1" "$(winpath "$rj_payload/escape")" "$(winpath "$rj_outside")" 2>&1)"
  echo "reparse-junction source junction: $junction_out"
  case "$junction_out" in
    junction:*) ;;
    *) fail_case "cannot create junction fixture: $junction_out" ;;
  esac
  if [ "$case_failed" = 0 ]; then
    source_info="$(run_ps "$ps_dir/reparse-info.ps1" "$(winpath "$rj_payload/escape")" 2>&1)"
    echo "reparse-junction source info: $source_info"
    case "$source_info" in
      reparse:*) ;;
      *) fail_case "junction fixture is not a reparse point: $source_info" ;;
    esac
  fi
  if [ "$case_failed" = 0 ]; then
    run_add "$rj_repo" "$rj_wt" junctionsmoke
    if [ "$ADD_EXIT" -eq 0 ]; then
      dest_info="$(run_ps "$ps_dir/reparse-info.ps1" "$(winpath "$rj_wt/payload/escape")" 2>&1)"
      echo "reparse-junction dest info: $dest_info"
      if [ "$(cat "$rj_wt/payload/inside.txt" 2>/dev/null)" != inside ]; then
        fail_case "success but payload file missing in dest"
      elif [ -e "$rj_wt/payload/escape/canary.txt" ]; then
        fail_case "dest contains outside-tree canary: junction was followed"
      elif [ "$dest_info" != dir ]; then
        fail_case "dest junction path is not a real directory: $dest_info"
      elif ! check_clean "$rj_wt"; then
        fail_case "dest status not clean"
      else
        pass_case "success, real dest directory, no outside canary, stdout=$ADD_OUT"
      fi
    elif refused_clean "$rj_repo" "$rj_wt"; then
      pass_case "correct refusal exit=$ADD_EXIT stdout=$ADD_OUT"
    else
      fail_case "unexpected outcome exit=$ADD_EXIT stdout=$ADD_OUT"
    fi
  fi
else
  fail_case "cannot init repo"
fi
case_name=case-collision
case_failed=0
cc_repo="$work_parent/case-collision/repo"
cc_wt="$work_parent/case-collision/wt-case"
if init_repo "$cc_repo"; then
  printf 'UPPERDATA\n' >"$cc_repo/Case.txt"
  git -C "$cc_repo" add . && git -C "$cc_repo" commit -q -m upper || fail_case "uppercase fixture commit failed"
  blob="$(printf 'LOWERDATA\n' | git -C "$cc_repo" hash-object -w --stdin)"
  git -C "$cc_repo" update-index --add --cacheinfo "100644,$blob,case.txt" &&
    git -C "$cc_repo" commit -q -m lower || fail_case "cannot track case-only collision in index"
  entries="$(git -C "$cc_repo" ls-files --stage | grep -E '[[:space:]](Case|case)\.txt$')"
  echo "case-collision index entries:"
  echo "$entries"
  entry_count="$(printf '%s\n' "$entries" | grep -c '100644 ' || true)"
  if [ "$entry_count" -ne 2 ] || ! printf '%s\n' "$entries" | grep -q 'Case.txt$' ||
     ! printf '%s\n' "$entries" | grep -q 'case.txt$'; then
    fail_case "fixture index does not hold both exact case variants"
  fi
  echo "case-collision source status: $(git -C "$cc_repo" status --porcelain 2>&1)"
  if [ "$case_failed" = 0 ]; then
    run_add "$cc_repo" "$cc_wt" collision
    entries_after="$(git -C "$cc_repo" ls-files --stage | grep -E '[[:space:]](Case|case)\.txt$')"
    if [ "$ADD_EXIT" -eq 0 ]; then
      names="$(run_ps "$ps_dir/exact-names.ps1" "$(winpath "$cc_wt")" 2>&1)"
      upper_content="$(cat "$cc_wt/Case.txt" 2>/dev/null || true)"
      lower_content="$(cat "$cc_wt/case.txt" 2>/dev/null || true)"
      echo "case-collision dest exact names: $names"
      echo "case-collision dest contents: Case.txt=$upper_content case.txt=$lower_content"
      echo "case-collision dest status: $(git -C "$cc_wt" status --porcelain 2>&1)"
      if ! printf '%s\n' "$names" | grep -qx 'Case.txt' ||
         ! printf '%s\n' "$names" | grep -qx 'case.txt' ||
         [ "$upper_content" != UPPERDATA ] || [ "$lower_content" != LOWERDATA ] ||
         [ "$entries_after" != "$entries" ] || ! check_clean "$cc_wt"; then
        fail_case "success lost a case variant or left dest dirty, stdout=$ADD_OUT"
      else
        pass_case "success, both exact tracked files present, stdout=$ADD_OUT"
      fi
    else
      case "$ADD_OUT" in
        *"(refused)"*) ;;
        *) fail_case "non-zero exit without clean refusal: $ADD_OUT" ;;
      esac
      if is_registered "$cc_repo" "$cc_wt"; then
        fail_case "refused add registered the worktree"
      fi
      if [ "$entries_after" != "$entries" ]; then
        fail_case "refused add changed the tracked case variants"
      fi
      if [ "$(cat "$cc_repo/Case.txt" 2>/dev/null)" != UPPERDATA ]; then
        fail_case "refused add changed source file contents"
      fi
      if [ -e "$cc_wt" ] && { [ -f "$cc_wt/.git" ] || [ -d "$cc_wt/.git" ]; }; then
        echo "case-collision dest status after refusal: $(git -C "$cc_wt" status --porcelain 2>&1)"
        check_clean "$cc_wt" || fail_case "dest status not clean after refusal"
      else
        echo "case-collision dest absent or unregistered after refusal"
      fi
      if [ "$case_failed" = 0 ]; then
        pass_case "correct refusal exit=$ADD_EXIT stdout=$ADD_OUT"
      fi
    fi
  fi
else
  fail_case "cannot init repo"
fi
case_name=symlink-policy
case_failed=0
sp_repo="$work_parent/symlink-policy/repo"
sp_wt="$work_parent/symlink-policy/wt-symlink"
if init_repo "$sp_repo"; then
  git -C "$sp_repo" config core.symlinks false
  printf 'targetdata\n' >"$sp_repo/target.txt"
  git -C "$sp_repo" add target.txt && git -C "$sp_repo" commit -q -m target || fail_case "target fixture commit failed"
  blob="$(printf 'target.txt' | git -C "$sp_repo" hash-object -w --stdin)"
  git -C "$sp_repo" update-index --add --cacheinfo "120000,$blob,link.txt" &&
    git -C "$sp_repo" commit -q -m addlink &&
    git -C "$sp_repo" reset --hard -q HEAD || fail_case "tracked symlink fixture failed"
  echo "symlink-policy core.symlinks=$(git -C "$sp_repo" config core.symlinks)"
  source_link="$(run_ps "$ps_dir/linkinfo.ps1" "$(winpath "$sp_repo/link.txt")" 2>&1)"
  echo "symlink-policy source linkinfo: $source_link"
  if [ "$source_link" != file ] || [ "$(cat "$sp_repo/link.txt" 2>/dev/null)" != target.txt ]; then
    fail_case "core.symlinks=false source is not a regular file with link text: $source_link"
  else
    run_add "$sp_repo" "$sp_wt" symlinks
    if [ "$ADD_EXIT" -eq 0 ]; then
      dest_link="$(run_ps "$ps_dir/linkinfo.ps1" "$(winpath "$sp_wt/link.txt")" 2>&1)"
      echo "symlink-policy dest linkinfo: $dest_link"
      if [ "$dest_link" != file ] ||
         [ "$(cat "$sp_wt/link.txt" 2>/dev/null)" != target.txt ] ||
         [ "$(cat "$sp_wt/target.txt" 2>/dev/null)" != targetdata ] ||
         ! check_clean "$sp_wt"; then
        fail_case "success but symlink policy not preserved: linkinfo=$dest_link stdout=$ADD_OUT"
      else
        pass_case "success, regular file with link text, stdout=$ADD_OUT"
      fi
    elif refused_clean "$sp_repo" "$sp_wt"; then
      pass_case "correct refusal exit=$ADD_EXIT stdout=$ADD_OUT"
    else
      fail_case "unexpected outcome exit=$ADD_EXIT stdout=$ADD_OUT"
    fi
  fi
else
  fail_case "cannot init repo"
fi
case_name=longpath-deep
case_failed=0
lp2_repo="$work_parent/longpath-deep/repo"
lp2_wt="$work_parent/longpath-deep/wt-deep"
rel2=""
i=1
while [ "$i" -le 9 ]; do
  rel2="${rel2}bbbbbbbbbbbbbbbbbbbbbbbbbbbbbb$(printf '%02d' "$i")/"
  i=$((i + 1))
done
lp2_file="$lp2_repo/${rel2}deep2.txt"
lp2_dest_dir="$lp2_wt/${rel2}"
lp2_dest_file="$lp2_dest_dir/deep2.txt"
if init_repo "$lp2_repo"; then
  mkdir_out="$(run_ps "$ps_dir/mkdir-long.ps1" "$(winpath "$lp2_repo/$rel2")")"
  echo "longpath-deep mkdir-long: $mkdir_out"
  len_src=${#lp2_file}
  len_dest=${#lp2_dest_file}
  echo "longpath-deep fixture file path len=$len_src dest len=$len_dest"
  if [ "$mkdir_out" != ok ]; then
    fail_case "cannot create deep directory path via PowerShell"
  elif [ "$len_src" -le 260 ] || [ "$len_dest" -le 260 ]; then
    fail_case "fixture path length not over 260"
  else
    write_out="$(run_ps "$ps_dir/write-long.ps1" "$(winpath "$lp2_file")" deep2)"
    echo "longpath-deep write-long: $write_out"
    if [ "$write_out" != ok ]; then
      fail_case "cannot write deep fixture file via PowerShell"
    else
      git -C "$lp2_repo" add -- "$lp2_file" &&
        git -C "$lp2_repo" commit -q -m init || fail_case "deep fixture commit failed"
      if [ "$case_failed" = 0 ]; then
        run_add "$lp2_repo" "$lp2_wt" deepsmoke
        if [ "$ADD_EXIT" -eq 0 ]; then
          dest_dir_kind="$(run_ps "$ps_dir/exists-long.ps1" "$(winpath "$lp2_dest_dir")" 2>&1)"
          dest_file_kind="$(run_ps "$ps_dir/exists-long.ps1" "$(winpath "$lp2_dest_file")" 2>&1)"
          echo "longpath-deep dest dir=$dest_dir_kind file=$dest_file_kind"
          if [ "$dest_dir_kind" != dir ] || [ "$dest_file_kind" != file ]; then
            fail_case "deep directory or file missing in dest"
          elif [ "$(cat "$lp2_dest_file" 2>/dev/null)" != deep2 ]; then
            fail_case "deep dest file content mismatch"
          elif ! check_clean "$lp2_wt"; then
            fail_case "dest status not clean"
          else
            pass_case "success deep directory and file verified, stdout=$ADD_OUT"
          fi
        elif refused_clean "$lp2_repo" "$lp2_wt"; then
          pass_case "correct refusal exit=$ADD_EXIT stdout=$ADD_OUT"
        else
          fail_case "unexpected outcome exit=$ADD_EXIT stdout=$ADD_OUT"
        fi
      fi
    fi
  fi
else
  fail_case "cannot init repo"
fi
case_name=strict-fs
case_failed=0
st_repo="$work_parent/strict-fs/repo"
st_wt="$work_parent/strict-fs/wt"
if init_repo "$st_repo"; then
  printf 'strict\n' >"$st_repo/file.txt"
  git -C "$st_repo" add -- file.txt &&
    git -C "$st_repo" commit -q -m init || fail_case "fixture commit failed"
  if [ "$case_failed" = 0 ]; then
    run_add "$st_repo" "$st_wt" strictfs --strict
    case "$work_volume_fs" in
      NTFS)
        if refused_clean "$st_repo" "$st_wt"; then
          pass_case "strict refused unsupported copy-on-write exit=$ADD_EXIT stdout=$ADD_OUT"
        else
          fail_case "strict did not refuse on NTFS exit=$ADD_EXIT stdout=$ADD_OUT"
        fi
        ;;
      ReFS)
        if [ "$ADD_EXIT" -eq 0 ] && [ "$(cat "$st_wt/file.txt" 2>/dev/null)" = strict ] && check_clean "$st_wt"; then
          pass_case "strict accepted ReFS stdout=$ADD_OUT"
          git -C "$st_repo" worktree remove --force "$st_wt" >/dev/null 2>&1
        else
          fail_case "strict failed on ReFS exit=$ADD_EXIT stdout=$ADD_OUT"
        fi
        ;;
      *)
        fail_case "unexpected work volume filesystem: $work_volume_fs"
        ;;
    esac
  fi
else
  fail_case "cannot init repo"
fi
if [ "$failed" = 0 ]; then
  echo "PASS windows-ntfs: all cases passed"
  exit 0
fi
echo "FAIL windows-ntfs: one or more cases failed"
exit 1
