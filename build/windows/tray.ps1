# Clicks the tray icon of Jentera, or opens the notifications: tray.ps1 left|right|notifications
param([Parameter(Mandatory)][ValidateSet('left', 'right', 'notifications')][string]$What)
$ErrorActionPreference = 'Stop'
Add-Type @'
using System;
using System.Runtime.InteropServices;
public static class Tray {
    [StructLayout(LayoutKind.Sequential)] public struct Rect { public int Left, Top, Right, Bottom; }
    [StructLayout(LayoutKind.Sequential)] struct Id { public int Size; public IntPtr Window; public uint Number; public Guid Guid; }
    [DllImport("shell32.dll")] static extern int Shell_NotifyIconGetRect(ref Id id, out Rect rect);
    [DllImport("user32.dll")] static extern IntPtr FindWindowEx(IntPtr parent, IntPtr after, string kind, string title);
    [DllImport("user32.dll")] static extern uint GetWindowThreadProcessId(IntPtr window, out uint process);
    [DllImport("user32.dll")] static extern bool SetCursorPos(int x, int y);
    [DllImport("user32.dll")] static extern void mouse_event(uint what, int x, int y, uint data, UIntPtr extra);
    [DllImport("user32.dll")] static extern void keybd_event(byte key, byte scan, uint what, UIntPtr extra);

    // Find looks at every hidden window of the process for one with an icon.
    public static bool Find(uint process, out Rect rect) {
        rect = new Rect();
        IntPtr messages = new IntPtr(-3), window = IntPtr.Zero;
        while ((window = FindWindowEx(messages, window, null, null)) != IntPtr.Zero) {
            uint owner;
            GetWindowThreadProcessId(window, out owner);
            for (uint n = 0; owner == process && n < 10; n++) {
                var id = new Id { Window = window, Number = n };
                id.Size = Marshal.SizeOf(id);
                if (Shell_NotifyIconGetRect(ref id, out rect) == 0) return true;
            }
        }
        return false;
    }
    public static void Click(int x, int y, bool right) {
        SetCursorPos(x, y);
        System.Threading.Thread.Sleep(300);
        mouse_event(right ? 8u : 2u, 0, 0, 0, UIntPtr.Zero);
        mouse_event(right ? 16u : 4u, 0, 0, 0, UIntPtr.Zero);
    }
    // Notifications presses Windows+N.
    public static void Notifications() {
        keybd_event(0x5B, 0, 0, UIntPtr.Zero); keybd_event(0x4E, 0, 0, UIntPtr.Zero);
        keybd_event(0x4E, 0, 2, UIntPtr.Zero); keybd_event(0x5B, 0, 2, UIntPtr.Zero);
    }
}
'@
if ($What -eq 'notifications') { [Tray]::Notifications(); return }
$app = (Get-Process Jentera)[0].Id
function Middle {
    $rect = New-Object Tray+Rect
    if (-not [Tray]::Find($app, [ref]$rect)) { throw 'tidak ada ikon di tray' }
    [int](($rect.Left + $rect.Right) / 2)
    [int](($rect.Top + $rect.Bottom) / 2)
}
# Of an icon that Windows hides, this is the place of the arrow.
$x, $y = Middle
[Tray]::Click($x, $y, $false)
Start-Sleep 2
$x2, $y2 = Middle
if ("$x,$y" -ne "$x2,$y2") { [Tray]::Click($x2, $y2, $What -eq 'right') }
"$x,$y lalu $x2,$y2"
