#!/usr/bin/env bash
set -u
bin="${SMOKE_BIN:?SMOKE_BIN required}"
work_parent="${SMOKE_WORK:?SMOKE_WORK required}"
failed=0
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
pass_case() {
  echo "CASE $case_name: PASS $*"
}
fail_case() {
  echo "CASE $case_name: FAIL $*"
  failed=1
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
  ADD_OUT_FILE="$work_parent/add-stdout.txt"
  ADD_ERR_FILE="$work_parent/add-stderr.txt"
  (cd "$repo" && git coworktree add -b "$branch" "$wt") >"$ADD_OUT_FILE" 2>"$ADD_ERR_FILE"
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
echo "work volume drive=$letter fs=$(powershell.exe -NoProfile -Command "(Get-Volume -DriveLetter '$letter' -ErrorAction SilentlyContinue).FileSystemType" 2>&1)"
echo "binary: $bin"
case_name=longpath
rel=""
i=1
while [ "$i" -le 8 ]; do
  rel="${rel}aaaaaaaaaaaaaaaaaaaaaaaaaaaaaa$(printf '%02d' "$i")/"
  i=$((i + 1))
done
lp_repo="$work_parent/longpath/${rel}repo"
lp_wt="$work_parent/longpath/${rel}wt-long"
lp_file="$lp_repo/${rel}deep.txt"
lp_dest="$lp_wt/${rel}deep.txt"
if init_repo "$lp_repo"; then
  if mkdir -p "$lp_repo/$rel"; then
    len_file=${#lp_file}
    len_dest=${#lp_dest}
    echo "longpath fixture file path len=$len_file dest len=$len_dest"
    if [ "$len_file" -gt 260 ] && [ "$len_dest" -gt 260 ]; then
      printf 'deep\n' >"$lp_file" || fail_case "cannot write deep fixture file"
      if [ "$failed" = 0 ]; then
        git -C "$lp_repo" add . >/dev/null 2>&1 && git -C "$lp_repo" commit -q -m init
        if [ $? -ne 0 ]; then
          fail_case "fixture commit failed"
        else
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
    else
      fail_case "fixture path length not over 260"
    fi
  else
    fail_case "cannot create deep directory path"
  fi
else
  fail_case "cannot init repo"
fi
case_name=acl-readonly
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
sym_repo="$work_parent/symlink/repo"
sym_wt="$work_parent/symlink/wt-sym"
if init_repo "$sym_repo"; then
  printf 'targetdata\n' >"$sym_repo/target.txt"
  git -C "$sym_repo" add target.txt && git -C "$sym_repo" commit -q -m target
  blob="$(printf 'target.txt' | git -C "$sym_repo" hash-object -w --stdin)"
  git -C "$sym_repo" update-index --add --cacheinfo "120000,$blob,link.txt"
  git -C "$sym_repo" commit -q -m addlink
  git -C "$sym_repo" reset --hard -q HEAD
  echo "symlink core.symlinks=$(git -C "$sym_repo" config core.symlinks 2>/dev/null || echo unset)"
  if [ -L "$sym_repo/link.txt" ]; then
    echo "symlink source link.txt is symlink -> $(readlink "$sym_repo/link.txt")"
  else
    echo "symlink source link.txt is regular file content=$(cat "$sym_repo/link.txt" 2>/dev/null)"
  fi
  privileged=0
  if ln -s target.txt "$sym_repo/fslink.txt" 2>/dev/null && [ -L "$sym_repo/fslink.txt" ]; then
    privileged=1
    echo "symlink fs creation succeeded (privileged)"
    rm -f "$sym_repo/fslink.txt"
    ln -s target.txt "$sym_repo/payload-link.txt" || fail_case "cannot create payload symlink fixture"
    [ -L "$sym_repo/payload-link.txt" ] || fail_case "payload symlink fixture is not a symlink"
  else
    rm -f "$sym_repo/fslink.txt"
    echo "symlink fs creation not privileged (no symlink created)"
  fi
  if [ "$failed" = 0 ]; then
    run_add "$sym_repo" "$sym_wt" symsmoke
    if [ "$ADD_EXIT" -ne 0 ]; then
      if [ "$privileged" = 0 ] && refused_clean "$sym_repo" "$sym_wt"; then
        pass_case "correct refusal without privilege stdout=$ADD_OUT"
      else
        fail_case "add failed exit=$ADD_EXIT privileged=$privileged stdout=$ADD_OUT"
      fi
    else
      ok=1
      if [ -L "$sym_wt/link.txt" ]; then
        rl="$(readlink "$sym_wt/link.txt")"
        echo "symlink dest link.txt symlink -> $rl"
        [ "$rl" = target.txt ] || ok=0
      elif [ -f "$sym_wt/link.txt" ]; then
        echo "symlink dest link.txt regular content=$(cat "$sym_wt/link.txt")"
        [ "$(cat "$sym_wt/link.txt")" = target.txt ] || ok=0
      else
        echo "symlink dest link.txt missing"
        ok=0
      fi
      if [ "$privileged" = 1 ]; then
        if [ -L "$sym_wt/payload-link.txt" ]; then
          prl="$(readlink "$sym_wt/payload-link.txt")"
          echo "symlink dest payload-link.txt symlink -> $prl"
          [ "$prl" = target.txt ] || ok=0
        else
          echo "symlink dest payload-link.txt is not a symlink"
          ok=0
        fi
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
    if [ "$failed" = 0 ]; then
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
if [ "$failed" = 0 ]; then
  echo "PASS windows-ntfs: all cases passed"
  exit 0
fi
echo "FAIL windows-ntfs: one or more cases failed"
exit 1
