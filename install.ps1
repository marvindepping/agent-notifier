# Installs Agent Notifier from the latest GitHub release and sets it up (Windows PowerShell 5.1 or later).
#   irm https://raw.githubusercontent.com/marvindepping/agent-notifier/main/install.ps1 | iex
# $env:AGENT_NOTIFIER_VERSION = 'v0.1.0' picks a release; $env:AGENT_NOTIFIER_DOWNLOAD_BASE points to a mirror.
& {
    $ErrorActionPreference = 'Stop'
    # The progress bar slows Invoke-WebRequest down considerably in Windows PowerShell.
    $ProgressPreference = 'SilentlyContinue'
    $repo = 'marvindepping/agent-notifier'

    if (-not [Environment]::Is64BitOperatingSystem) { throw 'Agent Notifier needs 64-bit Windows.' }
    $processor = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
    $arch = if ($processor -eq 'ARM64') { 'arm64' } else { 'amd64' }
    $archive = "agent-notifier_windows_$arch.zip"
    if ($env:AGENT_NOTIFIER_DOWNLOAD_BASE) {
        $base = $env:AGENT_NOTIFIER_DOWNLOAD_BASE
    } elseif ($env:AGENT_NOTIFIER_VERSION) {
        $base = "https://github.com/$repo/releases/download/$($env:AGENT_NOTIFIER_VERSION)"
    } else {
        $base = "https://github.com/$repo/releases/latest/download"
    }

    $tmp = Join-Path $env:TEMP ('agent-notifier-' + [guid]::NewGuid())
    New-Item -ItemType Directory -Path $tmp | Out-Null
    try {
        Invoke-WebRequest "$base/$archive" -OutFile (Join-Path $tmp $archive) -UseBasicParsing
        Invoke-WebRequest "$base/checksums.txt" -OutFile (Join-Path $tmp 'checksums.txt') -UseBasicParsing
        $line = Get-Content (Join-Path $tmp 'checksums.txt') | Where-Object { $_ -match "\s$([regex]::Escape($archive))$" }
        $expected = ($line -split '\s+')[0]
        $actual = (Get-FileHash (Join-Path $tmp $archive) -Algorithm SHA256).Hash.ToLower()
        if (-not $expected -or $expected -ne $actual) { throw "Checksum mismatch for $archive" }

        $dir = Join-Path $env:LOCALAPPDATA 'Programs\agent-notifier'
        New-Item -ItemType Directory -Force -Path $dir | Out-Null
        Expand-Archive (Join-Path $tmp $archive) -DestinationPath $tmp -Force
        Copy-Item (Join-Path $tmp 'agent-notifier.exe') (Join-Path $dir 'agent-notifier.exe') -Force
        Write-Host "Installed $dir\agent-notifier.exe"

        # Preserve the registry value's kind and literal references such as %USERPROFILE%.
        $environment = [Microsoft.Win32.Registry]::CurrentUser.CreateSubKey('Environment')
        $changed = $false
        try {
            $raw = $environment.GetValue('Path', $null, [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
            $kind = [Microsoft.Win32.RegistryValueKind]::ExpandString
            if ($null -ne $raw) {
                $kind = $environment.GetValueKind('Path')
                if ($kind -notin 'String', 'ExpandString') { throw "Unsupported user PATH registry type: $kind" }
            }
            $effective = [string]$raw
            if ($kind -eq 'ExpandString') { $effective = [Environment]::ExpandEnvironmentVariables($effective) }
            if (($effective -split ';') -notcontains $dir) {
                $separator = if ($raw -and -not $raw.EndsWith(';')) { ';' } else { '' }
                $environment.SetValue('Path', "$raw$separator$dir", $kind)
                $changed = $true
            }
        } finally {
            $environment.Close()
        }
        if ($changed) {
            if (-not ('AgentNotifier.EnvironmentChange' -as [type])) {
                Add-Type -Namespace AgentNotifier -Name EnvironmentChange -MemberDefinition @'
[System.Runtime.InteropServices.DllImport("user32.dll", CharSet = System.Runtime.InteropServices.CharSet.Unicode)]
public static extern System.IntPtr SendMessageTimeout(System.IntPtr hwnd, uint message, System.UIntPtr wParam,
    string lParam, uint flags, uint timeout, out System.UIntPtr result);
'@
            }
            # WM_SETTINGCHANGE with lParam "Environment" refreshes the shell for future terminals.
            $result = [UIntPtr]::Zero
            [void][AgentNotifier.EnvironmentChange]::SendMessageTimeout([IntPtr]0xffff, 0x001a, [UIntPtr]::Zero, 'Environment', 2, 1000, [ref]$result)
            Write-Host 'Added Agent Notifier to your user PATH.'
        }
        if (-not (($env:Path -split ';') -contains $dir)) {
            $env:Path = "$env:Path;$dir"
        }
        & (Join-Path $dir 'agent-notifier.exe') install
        if ($LASTEXITCODE -ne 0) { throw "Agent Notifier setup exited with code $LASTEXITCODE." }
    }
    finally {
        Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
    }
}
