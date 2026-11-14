# Run on native Windows amd64 from any location. Optional checks download tools.
[CmdletBinding()]
param(
    [string]$EvidenceDirectory = (Join-Path $env:TEMP ('openlune-windows-' + (Get-Date -Format 'yyyyMMdd-HHmmss'))),
    [switch]$FullSuite,
    [switch]$Managed,
    [switch]$Copilot,
    [switch]$Claude
)
$ErrorActionPreference = 'Stop'
$repository = (Resolve-Path (Join-Path $PSScriptRoot '../../../../..')).Path
New-Item -ItemType Directory -Force -Path $EvidenceDirectory | Out-Null
$EvidenceDirectory = (Resolve-Path $EvidenceDirectory).Path
$results = [System.Collections.Generic.List[object]]::new()
function Invoke-GoCheck {
    param([string]$Name, [string[]]$Arguments)
    $ErrorActionPreference = 'Continue'
    $log = Join-Path $EvidenceDirectory ($Name + '.log')
    & go @Arguments 2>&1 | Tee-Object -FilePath $log | Out-Host
    $code = $LASTEXITCODE
    $results.Add([pscustomobject]@{ name = $Name; exitCode = $code; log = $log })
}
function Invoke-ClaudeCheck {
    param([string]$Binary)
    $ErrorActionPreference = 'Continue'
    $log = Join-Path $EvidenceDirectory 'claude-native-mcp.log'
    if (-not (Get-Command python -ErrorAction SilentlyContinue)) {
        'Python is required for the optional Claude probe.' | Set-Content -Encoding utf8 $log
        $results.Add([pscustomobject]@{ name = 'claude-native-mcp'; exitCode = 127; log = $log })
        return
    }
    & python (Join-Path $PSScriptRoot 'claude-run.py') $Binary (Join-Path $EvidenceDirectory 'claude') 2>&1 | Tee-Object -FilePath $log | Out-Host
    $results.Add([pscustomobject]@{ name = 'claude-native-mcp'; exitCode = $LASTEXITCODE; log = $log })
}
Push-Location $repository
try {
    $hostRecord = [ordered]@{
        timestamp = (Get-Date).ToUniversalTime().ToString('o')
        os = [System.Runtime.InteropServices.RuntimeInformation]::OSDescription
        architecture = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString()
        go = (& go version | Out-String).Trim()
        goOS = (& go env GOOS | Out-String).Trim()
        goArchitecture = (& go env GOARCH | Out-String).Trim()
        revision = (& git rev-parse HEAD | Out-String).Trim()
        dirty = @(& git status --short)
        fullSuiteRequested = $FullSuite.IsPresent
        managedRequested = $Managed.IsPresent
        copilotRequested = $Copilot.IsPresent
        claudeRequested = $Claude.IsPresent
        claudeNativeClient = 'pending unless -Claude probe completes successfully'
    }
    $hostRecord | ConvertTo-Json -Depth 4 | Set-Content -Encoding utf8 (Join-Path $EvidenceDirectory 'host.json')
    if ($env:OS -ne 'Windows_NT' -or $hostRecord.architecture -ne 'X64' -or $hostRecord.goOS -ne 'windows' -or $hostRecord.goArchitecture -ne 'amd64') {
        throw 'This replay requires native Windows amd64; emulation/cross-compilation is not runtime qualification.'
    }

    # Historical Unix-only fixtures may fail on Windows. Run the full suite
    # explicitly when investigating portability; retain every failure in evidence.
    if ($FullSuite) {
        Invoke-GoCheck -Name 'full-suite' -Arguments @('test', '-count=1', './...')
    }
    Invoke-GoCheck -Name 'windows-cli' -Arguments @('test', '-count=1', '-v', './internal/cli', '-run', '^TestWindowsCLIExternalWorkflow$')
    Invoke-GoCheck -Name 'process-and-paths' -Arguments @('test', '-count=1', '-v', './internal/processcommand', './internal/externalcommand', './internal/processenv')
    Invoke-GoCheck -Name 'windows-boundaries' -Arguments @('test', '-count=1', '-v', './internal/state', './internal/manifest', './internal/initialization', './internal/provision', '-run', '^TestWindows')
    Invoke-GoCheck -Name 'mise-unit' -Arguments @('test', '-count=1', '-v', './internal/mise', '-run', '^Test(Windows|AcquisitionAndVerifiedOfflineReuse|DownloadFailuresLeaveNoExecutableAndCanRetry|StoredExecutableMustStillBeValid|UnsafeStoragePathsFailBeforeDownloading|CancellationBeforeAndDuringDownload|CancellationBeforePublicationDiscardsStagedExecutable|PublicationDoesNotOverwriteNewDestination|ConstructorAndPlatformBoundary|PinnedHostReleases)')

    $previousMise = $env:OPENLUNE_MISE_INTEGRATION
    $previousProvision = $env:OPENLUNE_PROVISION_INTEGRATION
    $previousMCP = $env:OPENLUNE_MCP_INTEGRATION
    try {
        if ($Managed) {
            $env:OPENLUNE_MISE_INTEGRATION = '1'
            $env:OPENLUNE_PROVISION_INTEGRATION = '1'
            Invoke-GoCheck -Name 'managed-acquisition' -Arguments @('test', '-count=1', '-v', './internal/mise', '-run', '^TestManagedReleaseIntegration$')
            Invoke-GoCheck -Name 'managed-provision' -Arguments @('test', '-count=1', '-v', './internal/provision', '-run', 'Integration$')
        }
        if ($Claude) {
            $binary = Join-Path $EvidenceDirectory 'openlune.exe'
            Invoke-GoCheck -Name 'claude-build' -Arguments @('build', '-o', $binary, './cmd/openlune')
            if ($results[$results.Count - 1].exitCode -eq 0) {
                Invoke-ClaudeCheck -Binary $binary
            }
        }
        if ($Copilot) {
            $env:OPENLUNE_MCP_INTEGRATION = '1'
            Invoke-GoCheck -Name 'copilot-native-mcp' -Arguments @('test', '-count=1', '-v', './internal/cli', '-run', '^TestNativeMCPIntegration$')
        }
    } finally {
        $env:OPENLUNE_MISE_INTEGRATION = $previousMise
        $env:OPENLUNE_PROVISION_INTEGRATION = $previousProvision
        $env:OPENLUNE_MCP_INTEGRATION = $previousMCP
    }
} finally {
    $results | ConvertTo-Json -Depth 4 | Set-Content -Encoding utf8 (Join-Path $EvidenceDirectory 'results.json')
    Pop-Location
}
Write-Host "Evidence: $EvidenceDirectory"
if (@($results | Where-Object { $_.exitCode -ne 0 }).Count -gt 0) {
    throw 'One or more checks failed; inspect results.json and logs. Do not report this run as qualified.'
}
