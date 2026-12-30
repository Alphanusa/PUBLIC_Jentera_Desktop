# Clicks the tray icon of Jentera, which Windows may keep behind the arrow: tray.ps1 left|right
param([Parameter(Mandatory)][ValidateSet('left', 'right')][string]$Button)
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
    // OpenHidden presses Windows+B, which selects the arrow, and then Enter.
    public static void OpenHidden() {
        keybd_event(0x5B, 0, 0, UIntPtr.Zero); keybd_event(0x42, 0, 0, UIntPtr.Zero);
        keybd_event(0x42, 0, 2, UIntPtr.Zero); keybd_event(0x5B, 0, 2, UIntPtr.Zero);
        System.Threading.Thread.Sleep(700);
        keybd_event(0x0D, 0, 0, UIntPtr.Zero); keybd_event(0x0D, 0, 2, UIntPtr.Zero);
        System.Threading.Thread.Sleep(1200);
    }
}
'@
$app = (Get-Process Jentera)[0].Id
$rect = New-Object Tray+Rect
if (-not [Tray]::Find($app, [ref]$rect)) { throw 'tidak ada ikon di tray' }
[Tray]::OpenHidden()
[void][Tray]::Find($app, [ref]$rect)
$x = [int](($rect.Left + $rect.Right) / 2); $y = [int](($rect.Top + $rect.Bottom) / 2)
[Tray]::Click($x, $y, $Button -eq 'right')
"$x,$y"
