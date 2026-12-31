# Answers the folder dialog with this title: folder.ps1 <title> [folder]. Without a folder it is cancelled.
param([Parameter(Mandatory)][string]$Title, [string]$Folder)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes
Add-Type -Namespace Win -Name Find -MemberDefinition '[DllImport("user32.dll", CharSet = CharSet.Unicode)] public static extern IntPtr FindWindow(string kind, string title);'
$window = [Win.Find]::FindWindow('#32770', $Title)
if ($window -eq [IntPtr]::Zero) { throw "tidak ada jendela $Title" }
$dialog = [System.Windows.Automation.AutomationElement]::FromHandle($window)

# The numbers are the same in every language: 1 chooses, 2 cancels, 1152 holds the folder.
function Part([string]$id) {
    $is = New-Object System.Windows.Automation.PropertyCondition ([System.Windows.Automation.AutomationElement]::AutomationIdProperty), $id
    $part = $dialog.FindFirst('Children', $is)
    if ($part) { return $part }
    $all = $dialog.FindAll('Children', [System.Windows.Automation.Condition]::TrueCondition) | ForEach-Object { "$($_.Current.AutomationId) $($_.Current.ClassName) $($_.Current.Name)" }
    throw "tidak ada $id di dialog: $($all -join '; ')"
}
if ($Folder) { (Part 1152).GetCurrentPattern([System.Windows.Automation.ValuePattern]::Pattern).SetValue($Folder) }
$button = Part $(if ($Folder) { 1 } else { 2 })
$button.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke()
