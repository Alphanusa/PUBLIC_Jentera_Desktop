# Answers the folder dialog with this title: folder.ps1 <title> [folder]. Without a folder it is cancelled.
param([Parameter(Mandatory)][string]$Title, [string]$Folder)
$ErrorActionPreference = 'Stop'
Add-Type @'
using System;
using System.Collections.Generic;
using System.Runtime.InteropServices;
using System.Text;
public static class Dialog {
    delegate bool Visit(IntPtr window, IntPtr extra);
    [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern IntPtr FindWindow(string kind, string title);
    [DllImport("user32.dll")] public static extern IntPtr GetDlgItem(IntPtr dialog, int id);
    [DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern IntPtr SendMessage(IntPtr window, uint what, IntPtr w, string text);
    [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern IntPtr SendMessage(IntPtr window, uint what, IntPtr w, StringBuilder text);
    [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr window, uint what, IntPtr w, IntPtr l);
    [DllImport("user32.dll")] static extern bool IsWindowVisible(IntPtr window);
    [DllImport("user32.dll")] static extern int GetDlgCtrlID(IntPtr window);
    [DllImport("user32.dll")] static extern uint GetWindowThreadProcessId(IntPtr window, out uint process);
    [DllImport("user32.dll")] static extern bool EnumThreadWindows(uint thread, Visit visit, IntPtr extra);
    [DllImport("user32.dll")] static extern bool EnumChildWindows(IntPtr window, Visit visit, IntPtr extra);

    // Texts lists what the windows of the thread of this dialog say.
    public static string Texts(IntPtr dialog) {
        var all = new List<string>();
        Visit add = (window, _) => {
            var text = new StringBuilder(300);
            SendMessage(window, 0x000D, (IntPtr)text.Capacity, text); // WM_GETTEXT
            if (IsWindowVisible(window) && text.Length > 0) all.Add(GetDlgCtrlID(window) + "=" + text);
            return true;
        };
        uint process;
        EnumThreadWindows(GetWindowThreadProcessId(dialog, out process), (window, _) => { add(window, _); EnumChildWindows(window, add, _); return true; }, IntPtr.Zero);
        return string.Join("; ", all);
    }
}
'@
$dialog = [Dialog]::FindWindow('#32770', $Title)
if ($dialog -eq [IntPtr]::Zero) { throw "tidak ada jendela $Title" }
function Part([int]$id) {
    $part = [Dialog]::GetDlgItem($dialog, $id)
    if ($part -eq [IntPtr]::Zero) { throw "tidak ada bagian $id di dialog: $([Dialog]::Texts($dialog))" }
    $part
}
# Windows gives these the same numbers in every language: 1152 holds the folder, 1 chooses, 2 cancels.
if ($Folder) { [Dialog]::SendMessage((Part 1152), 0x000C, [IntPtr]::Zero, $Folder) | Out-Null } # WM_SETTEXT
$button = if ($Folder) { 1 } else { 2 }
for ($i = 1; $i -le 2; $i++) {
    [Dialog]::PostMessage($dialog, 0x0111, [IntPtr]$button, (Part $button)) | Out-Null # WM_COMMAND, as a click sends it
    Start-Sleep 2
    if ([Dialog]::FindWindow('#32770', $Title) -eq [IntPtr]::Zero) { "dialog tertutup setelah klik ke-$i"; return }
    "dialog masih terbuka: $([Dialog]::Texts($dialog))"
}
throw 'dialog tidak menutup'
