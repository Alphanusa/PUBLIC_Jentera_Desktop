# Installs the app on a real Windows and uses it as someone who is not an administrator:
#   try.ps1 -Setup dist\Jentera-1.0.0-setup.exe -Shots shots
# Only for a computer that is thrown away afterwards, such as a CI runner. It needs an
# administrator, because it makes an account.
param([Parameter(Mandatory)][string]$Setup, [Parameter(Mandatory)][string]$Shots)
$ErrorActionPreference = 'Stop'
$root = Resolve-Path "$PSScriptRoot\..\.."
New-Item -ItemType Directory -Force $Shots | Out-Null
$Shots = Resolve-Path $Shots

function Install([string]$file) {
    $p = Start-Process $file '/S' -Wait -PassThru
    $p.ExitCode
}

# The app refuses to control a computer as an administrator, and CI runs as one.
$password = ConvertTo-SecureString "$([guid]::NewGuid())aA1!" -AsPlainText -Force
New-LocalUser uji -Password $password | Out-Null
Add-LocalGroupMember -SID S-1-5-32-545 -Member uji
$user = New-Object System.Management.Automation.PSCredential "$env:COMPUTERNAME\uji", $password

# The browser must open the login at once, not its own welcome.
New-Item -Force 'HKLM:\SOFTWARE\Policies\Microsoft\Edge' | Out-Null
Set-ItemProperty 'HKLM:\SOFTWARE\Policies\Microsoft\Edge' HideFirstRunExperience 1 -Type DWord
try { Set-DisplayResolution -Width 1600 -Height 900 -Force } catch { "layar tetap: $_" }

if ((Install $Setup) -ne 0) { throw 'pemasangan gagal' }
$app = "$env:ProgramFiles\Jentera\Jentera.exe"
if (-not (Test-Path $app)) { throw 'aplikasi tidak terpasang' }

$work = New-Item -ItemType Directory -Force "$env:PUBLIC\uji"
icacls $work /grant '*S-1-5-32-545:(OI)(CI)M' | Out-Null
$mcp = (New-Item -ItemType Directory -Force "$env:TEMP\jentera-mcp").FullName
$env:JENTERA_DATA = $mcp
$jentera = Start-Process "$root\dist\fake.exe" 'Get-ChildItem' -PassThru -RedirectStandardOutput "$work\jentera.txt" -RedirectStandardError "$work\jentera-err.txt"
Remove-Item Env:JENTERA_DATA
Set-Content "$work\mulai.cmd" @"
@set JENTERA_WEBVIEW2_ARGS=--remote-debugging-port=9333 --remote-allow-origins=*
@start "" "$app"
"@
Start-Process cmd "/c $work\mulai.cmd" -Credential $user -LoadUserProfile -UseNewEnvironment -WorkingDirectory $work

try {
    # AI apps start the program for MCP and read what it writes, though it has no console.
    for ($i = 0; $i -lt 20 -and -not (Select-String -Quiet -Path "$work\jentera.txt" -Pattern '^alamat '); $i++) { Start-Sleep 1 }
    node "$root\ui\e2e\stdio.mjs" "$app" $mcp $env:TEMP
    if ($LASTEXITCODE -ne 0) { throw 'percobaan stdio gagal' }

    $address = (Select-String -Path "$work\jentera.txt" -Pattern '^alamat (.*)').Matches[0].Groups[1].Value
    node "$root\ui\e2e\windows.mjs" $address "$work" "$Shots"
    if ($LASTEXITCODE -ne 0) { throw 'percobaan gagal' }
    if ((Install $Setup) -ne 2) { throw 'pemasangan ulang seharusnya ditolak saat aplikasi berjalan' }

    # Windows shows tray icons and notifications only for the account that owns the desktop.
    Stop-Process -Name Jentera -Force
    Start-Sleep 3
    Start-Process cmd "/c $work\mulai.cmd"
    node "$root\ui\e2e\windows.mjs" $address "$work" "$Shots" tray
    if ($LASTEXITCODE -ne 0) { throw 'percobaan tray gagal' }
} finally {
    powershell -NoProfile -File "$PSScriptRoot\shot.ps1" "$Shots\akhir.png"
    Get-Process | Where-Object { $_.Path -like '*Jentera*' -or $_.Name -in 'msedge', 'explorer' } | Format-Table Id, Name, SI, Path | Out-String
    '--- server tiruan'; Get-Content "$work\jentera.txt", "$work\jentera-err.txt"
    foreach ($data in 'C:\Users\uji\AppData\Local', $env:LOCALAPPDATA) {
        "--- aplikasi, $data"; Get-Content "$data\Jentera\jentera.log" -ErrorAction SilentlyContinue
    }
    Get-Process Jentera -ErrorAction SilentlyContinue | Stop-Process -Force
    Stop-Process $jentera -Force
}

Start-Sleep 2
Start-Process "$env:ProgramFiles\Jentera\Hapus Jentera.exe" '/S' -Wait
for ($i = 0; $i -lt 20 -and (Test-Path $app); $i++) { Start-Sleep 1 }
if (Test-Path $app) { throw 'aplikasi tidak terhapus' }
'berhasil'
