$ErrorActionPreference = 'Continue'
$resultDir = $env:ARTIFACT_DIR
if ([string]::IsNullOrWhiteSpace($resultDir)) {
  $resultDir = Join-Path $env:RUNNER_TEMP 'refs-artifact'
}
New-Item -ItemType Directory -Force -Path $resultDir | Out-Null
$result = Join-Path $resultDir 'result.txt'
function Log([string]$m) {
  $m | Tee-Object -FilePath $result -Append
}
function Fail([string]$m) {
  Log ("FAIL refs: " + $m)
  exit 1
}
Log "=== windows-refs start ==="
Log ("ps: " + $PSVersionTable.PSVersion.ToString())
Log ("os: " + [Environment]::OSVersion.VersionString)
try {
  $ci = Get-ComputerInfo -Property OsName, OsBuildNumber -ErrorAction Stop
  Log ("osname: " + $ci.OsName + " build: " + $ci.OsBuildNumber)
} catch {
  Log ("Get-ComputerInfo failed: " + $_.Exception.Message)
}
Log ("user: " + [System.Security.Principal.WindowsIdentity]::GetCurrent().Name)
$isAdmin = ([Security.Principal.WindowsPrincipal][System.Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([System.Security.Principal.WindowsBuiltInRole]::Administrator)
Log ("isAdmin: " + $isAdmin)
& git --version 2>&1 | Tee-Object -FilePath $result -Append
& go version 2>&1 | Tee-Object -FilePath $result -Append
$hv = Get-Command New-VHD -ErrorAction SilentlyContinue
Log ("New-VHD available: " + [bool]$hv)
$hvMount = Get-Command Mount-VHD -ErrorAction SilentlyContinue
Log ("Mount-VHD available: " + [bool]$hvMount)
$letter = $null
foreach ($l in @('R', 'S', 'T', 'U', 'V', 'W', 'X', 'Y', 'Z')) {
  if (-not (Test-Path ($l + ':\'))) {
    $letter = $l
    break
  }
}
if (-not $letter) {
  Fail "no free drive letter in R-Z"
}
Log ("chosen letter: " + $letter)
$vhd = Join-Path $env:RUNNER_TEMP 'refs-test.vhdx'
if (Test-Path $vhd) {
  Remove-Item $vhd -Force
}
$success = $false
$method = ''
$errors = @()
function Detach-Vhd {
  try {
    $dismount = Get-Command Dismount-VHD -ErrorAction SilentlyContinue
    if ($dismount) {
      Dismount-VHD -Path $vhd -ErrorAction SilentlyContinue
    }
  } catch {
    Log ("Dismount-VHD failed: " + $_.Exception.Message)
  }
  try {
    $dscript = Join-Path $env:RUNNER_TEMP 'refs-detach.txt'
    $dcontent = "select vdisk file=`"$vhd`"`r`ndetach vdisk`r`n"
    Set-Content -Path $dscript -Value $dcontent -Encoding Ascii
    $dout = & diskpart.exe /s $dscript 2>&1 | Out-String
    Log $dout.TrimEnd()
    if ($dout -match 'already detached') {
      Log "detach tolerated: virtual disk already detached"
    } elseif ($dout -match 'error') {
      Log "detach diskpart reported an error (see output above); cleanup continues on ephemeral runner"
    }
  } catch {
    Log ("diskpart detach failed: " + $_.Exception.Message)
  }
}
Log "diskpart attempt:"
$dpScript = Join-Path $env:RUNNER_TEMP 'refs-setup.txt'
$dpContent = "create vdisk file=`"$vhd`" maximum=4096 type=expandable`r`nselect vdisk file=`"$vhd`"`r`nattach vdisk`r`ncreate partition primary`r`nformat fs=refs quick label=REFSTEST`r`nassign letter=$letter`r`n"
Set-Content -Path $dpScript -Value $dpContent -Encoding Ascii
& diskpart.exe /s $dpScript 2>&1 | Tee-Object -FilePath $result -Append
$dpExit = $LASTEXITCODE
Log ("diskpart exit: " + $dpExit)
$vol = Get-Volume -DriveLetter $letter -ErrorAction SilentlyContinue
if ($vol -and $vol.FileSystemType -eq 'ReFS') {
  $success = $true
  $method = 'diskpart'
} elseif ($vol) {
  $errors += "diskpart produced volume type $($vol.FileSystemType) on letter $letter"
} else {
  $errors += "diskpart produced no volume on letter $letter exit=$dpExit"
}
if ($vol) {
  Log ("diskpart verify letter=$letter fstype=$($vol.FileSystemType) size=$($vol.Size)")
}
if ((-not $success) -and $hv -and $hvMount) {
  try {
    Log "hyperv attempt:"
    if (Test-Path $vhd) {
      Remove-Item $vhd -Force -ErrorAction SilentlyContinue
    }
    New-VHD -Path $vhd -SizeBytes 4294967296 -Dynamic -ErrorAction Stop | Out-Null
    $mounted = Mount-VHD -Path $vhd -PassThru -ErrorAction Stop
    $diskNum = $mounted.DiskNumber
    Log ("hyperv disk number: " + $diskNum)
    Initialize-Disk -Number $diskNum -PartitionStyle MBR -ErrorAction Stop | Out-Null
    $part = New-Partition -DiskNumber $diskNum -UseMaximumSize -AssignDriveLetter -ErrorAction Stop
    $letter2 = $part.DriveLetter
    Format-Volume -Partition $part -FileSystem ReFS -Confirm:$false -ErrorAction Stop | Out-Null
    $vol2 = Get-Volume -DriveLetter $letter2 -ErrorAction SilentlyContinue
    if ($vol2 -and $vol2.FileSystemType -eq 'ReFS') {
      $success = $true
      $method = 'hyperv'
      $letter = $letter2
    } else {
      $errors += "hyperv formatted volume is not ReFS on letter $letter2"
    }
  } catch {
    $errors += "hyperv attempt failed: $($_.Exception.Message)"
    Log ("hyperv attempt failed: " + $_.Exception.Message)
  }
}
if (-not $success) {
  Log "LIMITATION: ReFS volume could not be created on this runner."
  foreach ($e in $errors) {
    Log ("limitation error: " + $e)
  }
  Log "closest runtime proof on NTFS follows; job still fails after it"
  $binPath = Join-Path $PWD.Path 'git-coworktree.exe'
  $binDir = Split-Path $binPath -Parent
  if (Test-Path $binPath) {
    Log "doctor on runner temp (NTFS):"
    & $binPath doctor $env:RUNNER_TEMP 2>&1 | Tee-Object -FilePath $result -Append
    Log ("doctor exit: " + $LASTEXITCODE)
  } else {
    Log "doctor binary missing at $binPath"
  }
  $bashPath = Join-Path $env:ProgramFiles 'Git\bin\bash.exe'
  if (Test-Path $bashPath) {
    $env:SMOKE_REQUIRE = 'any'
    $env:SMOKE_WORK = (Join-Path $env:RUNNER_TEMP 'refs-fallback-smoke')
    $env:SMOKE_BIN = $binPath
    $wsUnix = & $bashPath -lc ("cygpath -u '" + ($PWD.Path -replace '\\', '/') + "'")
    & $bashPath -lc ("cd '" + $wsUnix.Trim() + "' && bash .github/scripts/smoke.sh") 2>&1 | Tee-Object -FilePath $result -Append
    Log ("fallback NTFS smoke exit: " + $LASTEXITCODE)
  } else {
    Log "git-bash missing at $bashPath"
  }
  Detach-Vhd
  Fail "ReFS unavailable on this runner; see LIMITATION evidence above; failing by design, never skipping"
}
$vol = Get-Volume -DriveLetter $letter -ErrorAction SilentlyContinue
Log ("refs volume ready method=$method letter=$letter fstype=$($vol.FileSystemType) size=$($vol.Size)")
$bash = Join-Path $env:ProgramFiles 'Git\bin\bash.exe'
if (-not (Test-Path $bash)) {
  Detach-Vhd
  Fail "git-bash not found at $bash"
}
$smokeParent = ($letter + ':\smoke-work')
New-Item -ItemType Directory -Force -Path $smokeParent | Out-Null
$smokeVol = Get-Volume -DriveLetter $letter -ErrorAction SilentlyContinue
Log ("smoke work parent: " + $smokeParent + " volume fstype: " + $smokeVol.FileSystemType)
if (-not $smokeVol -or $smokeVol.FileSystemType -ne 'ReFS') {
  Detach-Vhd
  Fail "smoke work volume is not ReFS"
}
$env:SMOKE_REQUIRE = 'reflink'
$env:SMOKE_WORK = ($letter + ':/smoke-work')
$env:SMOKE_BIN = (Join-Path $PWD.Path 'git-coworktree.exe')
Log "doctor dest on ReFS volume:"
& $env:SMOKE_BIN doctor ($letter + ':\') 2>&1 | Tee-Object -FilePath $result -Append
Log ("doctor exit: " + $LASTEXITCODE)
$env:SMOKE_MIN_FILE_BYTES = '65536'
Log "smoke fixture min file bytes: 65536"
if (-not (Test-Path $env:SMOKE_BIN)) {
  Detach-Vhd
  Fail "binary missing at $env:SMOKE_BIN"
}
$wsUnix = & $bash -lc ("cygpath -u '" + ($PWD.Path -replace '\\', '/') + "'")
Log ("workspace unix: " + $wsUnix)
& $bash -lc ("cd '" + $wsUnix.Trim() + "' && bash .github/scripts/smoke.sh") 2>&1 | Tee-Object -FilePath $result -Append
$smokeExit = $LASTEXITCODE
if ($smokeExit -ne 0) {
  Detach-Vhd
  Fail "smoke on ReFS failed exit=$smokeExit"
}
$soakNote = 'no soak requested'
if ($env:REFS_SOAK -eq '1') {
  $soakTmp = ($letter + ':\soak-tmp')
  New-Item -ItemType Directory -Force -Path $soakTmp | Out-Null
  $soakVol = Get-Volume -DriveLetter $letter -ErrorAction SilentlyContinue
  if (-not $soakVol -or $soakVol.FileSystemType -ne 'ReFS') {
    Detach-Vhd
    Fail "soak temp volume is not ReFS"
  }
  Log ("running gated seed soak on ReFS volume letter=" + $letter + " fstype=" + $soakVol.FileSystemType + " tmp=" + $soakTmp)
  $oldTmp = $env:TMP
  $oldTemp = $env:TEMP
  $oldSoak = $env:COWORKTREE_SOAK
  $env:TMP = $soakTmp
  $env:TEMP = $soakTmp
  $env:TMPDIR = $soakTmp
  $env:COWORKTREE_SOAK = '1'
  & go test ./internal/seed -run TestSoak -count=1 -v 2>&1 | Tee-Object -FilePath $result -Append
  $soakExit = $LASTEXITCODE
  $env:TMP = $oldTmp
  $env:TEMP = $oldTemp
  $env:COWORKTREE_SOAK = $oldSoak
  if ($soakExit -ne 0) {
    Detach-Vhd
    Fail "seed soak on ReFS failed exit=$soakExit"
  }
  $soakNote = "gated seed soak passed on ReFS volume letter=$letter"
}
$env:SMOKE_WORK = ($letter + ':/adversarial-work')
Log ("windows-ntfs on ReFS work parent: " + $env:SMOKE_WORK)
$ntfsOut = & $bash -lc ("cd '" + $wsUnix.Trim() + "' && bash .github/scripts/windows-ntfs.sh") 2>&1 | Tee-Object -FilePath $result -Append
$ntfsExit = $LASTEXITCODE
Log ("windows-ntfs on ReFS exit: " + $ntfsExit)
if ($ntfsExit -ne 0) {
  Detach-Vhd
  Fail ("windows-ntfs cases on ReFS failed exit=" + $ntfsExit)
}
foreach ($caseName in @('reparse-junction', 'case-collision', 'symlink-policy', 'longpath-deep')) {
  $marker = "CASE {0}: PASS" -f $caseName
  if (-not ($ntfsOut -match [regex]::Escape($marker))) {
    Detach-Vhd
    Fail ("missing PASS line for " + $caseName + " on ReFS")
  }
}
Log "PASS refs: reflink seed on ReFS volume letter=$letter method=$method clean status list identical remove ok; $soakNote; adversarial cases PASS"
Detach-Vhd
exit 0
