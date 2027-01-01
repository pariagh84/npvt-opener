param($Name, $Id, $Setup, $File)
$ErrorActionPreference = "Stop"; $bad = 0
$p = Start-Process $Setup -ArgumentList "/VERYSILENT /SUPPRESSMSGBOXES /NORESTART" -Wait -PassThru
if ($p.ExitCode -ne 0) { Write-Output "FAIL: does not install ($($p.ExitCode))"; exit 1 }
$dir = Join-Path $env:ProgramFiles $Name; $exe = Join-Path $dir "$Id.exe"
Copy-Item "$env:MESA\opengl32.dll", "$env:MESA\libgallium_wgl.dll" $dir
$env:GALLIUM_DRIVER = "llvmpipe" # Mesa's choice for a computer without any graphics card
$log = @{ RedirectStandardError = (Join-Path (Get-Location) "pictures\log.txt"); PassThru = $true }
if ($File) { $File = (Resolve-Path $File).Path; $app = Start-Process $exe -ArgumentList "`"$File`"" @log } else { $app = Start-Process $exe @log }
Start-Sleep 12
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
$b = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
$bmp = New-Object System.Drawing.Bitmap $b.Width, $b.Height
[System.Drawing.Graphics]::FromImage($bmp).CopyFromScreen($b.Location, [System.Drawing.Point]::Empty, $b.Size)
$bmp.Save((Join-Path (Get-Location) "pictures\start.png"))
$app.Refresh()
if ($app.HasExited) { Write-Output "FAIL: ended by itself ($($app.ExitCode))"; Get-Content "pictures\log.txt" | Select-Object -First 40; $bad = 1 }
else {
  $again = Start-Process $exe -PassThru; if (!$again.WaitForExit(8000)) { Write-Output "FAIL: runs twice"; $bad = 1; $again.Kill() }
  [void]$app.CloseMainWindow(); if (!$app.WaitForExit(12000)) { Write-Output "FAIL: does not close"; $bad = 1; $app.Kill() }
}
if ($File) { $t = (cmd /c "assoc .npvt"); Write-Output $t; if ($t -notmatch $Id) { Write-Output "FAIL: files are not opened with it"; $bad = 1 } }
Remove-Item "$dir\opengl32.dll", "$dir\libgallium_wgl.dll"
Start-Process (Join-Path $dir "unins000.exe") -ArgumentList "/VERYSILENT" -Wait; Start-Sleep 2
if (Test-Path $exe) { Write-Output "FAIL: does not uninstall"; $bad = 1 }
if (!$bad) { Write-Output "ok" }
exit $bad
