# Answers the folder dialog with this title: folder.ps1 <title> [folder]. Without a folder it is cancelled.
param([Parameter(Mandatory)][string]$Title, [string]$Folder)
$ErrorActionPreference = 'Stop'
Add-Type @'
using System;
using System.Runtime.InteropServices;
public static class Dialog {
    [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern IntPtr FindWindow(string kind, string title);
    [DllImport("user32.dll")] public static extern IntPtr GetDlgItem(IntPtr dialog, int id);
    [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern IntPtr SendMessage(IntPtr window, uint what, IntPtr w, string text);
    [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr window, uint what, IntPtr w, IntPtr l);
}
'@
$dialog = [Dialog]::FindWindow('#32770', $Title)
if ($dialog -eq [IntPtr]::Zero) { throw "tidak ada jendela $Title" }

# Windows gives these the same numbers in every language: 1152 holds the folder, 1 chooses, 2 cancels.
if ($Folder) { [Dialog]::SendMessage([Dialog]::GetDlgItem($dialog, 1152), 0x000C, [IntPtr]::Zero, $Folder) | Out-Null } # WM_SETTEXT
$button = if ($Folder) { 1 } else { 2 }
# The first click on a folder that was filled in opens it, the second chooses it.
for ($i = 0; $i -lt 2; $i++) {
    [Dialog]::PostMessage($dialog, 0x0111, [IntPtr]$button, [Dialog]::GetDlgItem($dialog, $button)) | Out-Null # WM_COMMAND, as a click sends it
    Start-Sleep 2
    if ([Dialog]::FindWindow('#32770', $Title) -eq [IntPtr]::Zero) { return }
}
throw 'dialog tidak menutup'
