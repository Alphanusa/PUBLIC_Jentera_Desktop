# Types into the window with this title: keys.ps1 <title> <keys, as SendKeys writes them>
param([Parameter(Mandatory)][string]$Title, [Parameter(Mandatory)][string]$Keys)
$ErrorActionPreference = 'Stop'
if (-not (New-Object -ComObject WScript.Shell).AppActivate($Title)) { throw "tidak ada jendela $Title" }
Start-Sleep 1
Add-Type -AssemblyName System.Windows.Forms
[System.Windows.Forms.SendKeys]::SendWait($Keys)
