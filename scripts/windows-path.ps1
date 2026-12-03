param(
    [Parameter(Mandatory)][ValidateSet('Add', 'Remove', 'Stop')][string]$Action,
    [Parameter(Mandatory)][string]$Directory
)

$ErrorActionPreference = 'Stop'
if ($Action -eq 'Stop') {
    $binary = Join-Path $Directory 'vire.exe'
    $running = @(Get-Process -Name vire -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $binary })
    if ($running.Count) {
        & $binary _stop-page
        if ($LASTEXITCODE -ne 0) { throw "Vire returned exit code $LASTEXITCODE while stopping its review server." }
        Wait-Process -InputObject $running -Timeout 20
    }
    return
}

$user = [Microsoft.Win32.Registry]::CurrentUser
$environment = $user.CreateSubKey('Environment')
$product = $user.CreateSubKey('Software\Microsoft\Windows\CurrentVersion\Uninstall\Vire')
try {
    $hasPath = $environment.GetValueNames() -contains 'Path'
    $currentPath = $environment.GetValue('Path', '', 'DoNotExpandEnvironmentNames')
    $entries = if ($currentPath) { $currentPath.Split(';') }
    $entries = @($entries | Where-Object { $null -ne $_ })
    $managed = $product.GetValue('ManagedPath', '')
    if ($Action -eq 'Add') {
        if ($entries | Where-Object { $_.Trim('"').TrimEnd('\') -eq $Directory }) { return }
        $entries += $Directory
        $product.SetValue('ManagedPath', $Directory)
        $product.SetValue('CreatedUserPath', [int](-not $hasPath))
    } else {
        if ($managed -ne $Directory) { return }
        $index = [Array]::LastIndexOf($entries, $Directory)
        if ($index -lt 0) { return }
        $entries = @(for ($i = 0; $i -lt $entries.Count; $i++) {
            if ($i -ne $index) { $entries[$i] }
        })
    }
    if ($Action -eq 'Remove' -and !$entries.Count -and $product.GetValue('CreatedUserPath', 0)) {
        $environment.DeleteValue('Path', $false)
    } else {
        $kind = if ($hasPath) { $environment.GetValueKind('Path') } else { 'ExpandString' }
        $environment.SetValue('Path', ($entries -join ';'), $kind)
    }
} finally {
    $product.Dispose()
    $environment.Dispose()
}

Add-Type @'
using System;
using System.Runtime.InteropServices;
public static class VireEnvironment {
    [DllImport("user32.dll", CharSet = CharSet.Unicode)]
    public static extern IntPtr SendMessageTimeout(IntPtr window, uint message, IntPtr param, string area, uint flags, uint ms, out IntPtr result);
}
'@
$result = [IntPtr]::Zero
[void][VireEnvironment]::SendMessageTimeout([IntPtr]0xffff, 0x001a, [IntPtr]::Zero, 'Environment', 2, 2000, [ref]$result)
