# =============================================================================
# Mekari E-Sign Windows Installer Builder (SQLite-only)
# =============================================================================
# Builds a self-contained Windows installer with no external services:
# - Main application executable (with embedded SQLite driver)
# - Inno Setup installer
#
# Requirements:
# - Go 1.24+
# - PowerShell 5.1+
# - Inno Setup 6 (optional, for building installer)
#
# Usage:
#   .\build-windows.ps1                    # Build everything
#   .\build-windows.ps1 -Version "1.2.1"   # Build with specific version
#   .\build-windows.ps1 -SkipInstaller     # Only build exe + release ZIP
#   .\build-windows.ps1 -Clean             # Clean build artifacts
# =============================================================================

param(
    [string]$Version = "1.0.0",
    [string]$GitHubOwner = "muhammadsuryono",
    [string]$GitHubRepo = "mekari-esign-go",
    [switch]$SkipDownloads,   # Kept for backwards compatibility; no downloads needed
    [switch]$SkipInstaller,
    [switch]$Clean
)

$ErrorActionPreference = "Stop"

# Configuration
$PROJECT_ROOT = $PSScriptRoot
$BUILD_DIR = Join-Path $PROJECT_ROOT "bin\windows"
$DIST_DIR = Join-Path $PROJECT_ROOT "dist"

# =============================================================================
# Helper Functions
# =============================================================================

function Write-Header {
    param([string]$Message)
    Write-Host ""
    Write-Host "=" * 60 -ForegroundColor Cyan
    Write-Host " $Message" -ForegroundColor Cyan
    Write-Host "=" * 60 -ForegroundColor Cyan
}

function Write-Step {
    param([string]$Step, [string]$Message)
    Write-Host "[$Step] $Message" -ForegroundColor Yellow
}

function Write-Success {
    param([string]$Message)
    Write-Host "[OK] $Message" -ForegroundColor Green
}

function Write-Warn {
    param([string]$Message)
    Write-Host "[WARN] $Message" -ForegroundColor DarkYellow
}

# =============================================================================
# Clean
# =============================================================================

if ($Clean) {
    Write-Header "Cleaning Build Artifacts"

    if (Test-Path $BUILD_DIR) { Remove-Item $BUILD_DIR -Recurse -Force }
    if (Test-Path $DIST_DIR) { Remove-Item $DIST_DIR -Recurse -Force }

    Write-Success "Cleaned!"
    exit 0
}

# =============================================================================
# Main Build
# =============================================================================

Write-Header "Mekari E-Sign Windows Installer Builder"
Write-Host "Version: $Version"
Write-Host "Database: SQLite (embedded in executable, no external DB service)"
Write-Host "GitHub: $GitHubOwner/$GitHubRepo"
Write-Host ""

# Create directories
New-Item -ItemType Directory -Force -Path $BUILD_DIR | Out-Null
New-Item -ItemType Directory -Force -Path $DIST_DIR | Out-Null

# =============================================================================
# Step 1: Build Go Application
# =============================================================================

Write-Step "1/3" "Building Go application for Windows..."

$env:GOOS = "windows"
$env:GOARCH = "amd64"
$env:CGO_ENABLED = "0"

$ldflags = @(
    "-X mekari-esign/updater.Version=$Version",
    "-X mekari-esign/updater.DefaultConfig.Owner=$GitHubOwner",
    "-X mekari-esign/updater.DefaultConfig.Repo=$GitHubRepo",
    "-s",
    "-w"
) -join " "

Push-Location $PROJECT_ROOT
try {
    Write-Host "  Running go mod tidy..."
    & go mod tidy

    Write-Host "  Compiling..."
    & go build -ldflags $ldflags -o "$BUILD_DIR\mekari-esign.exe" .\cmd\service\main.go

    if ($LASTEXITCODE -ne 0) {
        throw "Go build failed!"
    }
} finally {
    Pop-Location
}

Write-Success "Build complete: $BUILD_DIR\mekari-esign.exe"

# =============================================================================
# Step 2: Build Installer
# =============================================================================

if (-not $SkipInstaller) {
    Write-Step "2/3" "Building Inno Setup installer..."

    # Find Inno Setup compiler
    $ISCC_PATHS = @(
        "C:\Program Files (x86)\Inno Setup 6\ISCC.exe",
        "C:\Program Files\Inno Setup 6\ISCC.exe",
        "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe",
        "${env:ProgramFiles}\Inno Setup 6\ISCC.exe"
    )

    $ISCC = $null
    foreach ($path in $ISCC_PATHS) {
        if (Test-Path $path) {
            $ISCC = $path
            break
        }
    }

    if ($ISCC) {
        # Update version in setup.iss
        $setupIss = Join-Path $PROJECT_ROOT "installer\inno-setup\setup.iss"
        $content = Get-Content $setupIss -Raw
        $content = $content -replace '#define MyAppVersion ".*"', "#define MyAppVersion `"$Version`""
        Set-Content $setupIss -Value $content

        # Build installer
        & $ISCC $setupIss

        if ($LASTEXITCODE -eq 0) {
            $installerPath = Join-Path $DIST_DIR "MekariEsignSetup-$Version.exe"
            Write-Success "Installer created: $installerPath"
        } else {
            Write-Warn "Inno Setup build failed!"
        }
    } else {
        Write-Warn "Inno Setup not found. Please install from: https://jrsoftware.org/isinfo.php"
        Write-Host "  After installing, run: ISCC.exe installer\inno-setup\setup.iss"
    }
} else {
    Write-Step "2/3" "Skipping installer build..."
}

# =============================================================================
# Step 3: Create Release Package (ZIP)
# =============================================================================

Write-Step "3/3" "Creating Release Package"

$releaseZip = Join-Path $DIST_DIR "mekari-esign-windows-amd64.zip"
$releaseDir = Join-Path $env:TEMP "mekari-esign-release"

# Create release directory
if (Test-Path $releaseDir) { Remove-Item $releaseDir -Recurse -Force }
New-Item -ItemType Directory -Force -Path $releaseDir | Out-Null

# Copy files
Copy-Item "$BUILD_DIR\mekari-esign.exe" -Destination $releaseDir
Copy-Item (Join-Path $PROJECT_ROOT "config.example.yml") -Destination (Join-Path $releaseDir "config.yml")

# Create ZIP
if (Test-Path $releaseZip) { Remove-Item $releaseZip -Force }
Compress-Archive -Path "$releaseDir\*" -DestinationPath $releaseZip -CompressionLevel Optimal

# Calculate checksum
$hash = Get-FileHash $releaseZip -Algorithm SHA256
$checksumFile = Join-Path $DIST_DIR "mekari-esign-windows-amd64.zip.sha256"
"$($hash.Hash.ToLower())  mekari-esign-windows-amd64.zip" | Set-Content $checksumFile

# Cleanup
Remove-Item $releaseDir -Recurse -Force

Write-Success "Release package: $releaseZip"
Write-Success "Checksum: $checksumFile"

# =============================================================================
# Summary
# =============================================================================

Write-Header "Build Complete!"

Write-Host ""
Write-Host "Output files:"
Write-Host "  - Executable: $BUILD_DIR\mekari-esign.exe"
Write-Host "  - Release ZIP: $releaseZip"
Write-Host "  - Checksum: $checksumFile"

if (Test-Path (Join-Path $DIST_DIR "MekariEsignSetup-$Version.exe")) {
    Write-Host "  - Installer: $(Join-Path $DIST_DIR "MekariEsignSetup-$Version.exe")"
}

Write-Host ""
Write-Host "Next steps:"
Write-Host "  1. Create a GitHub release with tag 'v$Version'"
Write-Host "  2. Upload mekari-esign-windows-amd64.zip as release asset"
Write-Host "  3. Upload MekariEsignSetup-$Version.exe as release asset"
Write-Host ""

# Create GitHub release notes template
$releaseNotes = @"
# Mekari E-Sign v$Version

## Installation

### Option 1: Installer (Recommended)
Download and run ``MekariEsignSetup-$Version.exe``. No PostgreSQL or Redis installation required:
- Mekari E-Sign Service (includes embedded SQLite database at ``data\mekari_esign.db``)
- Auto-start configuration
- Scheduled daily updates

### Option 2: Manual Installation
1. Download ``mekari-esign-windows-amd64.zip``
2. Extract to your desired location
3. Configure ``config.yml``
4. Run ``mekari-esign.exe -install`` as Administrator

## Verify Download
``sha256sum -c mekari-esign-windows-amd64.zip.sha256``

## Auto-Update
Existing installations will automatically check for updates daily at 3:00 AM.
To manually update, run: ``mekari-esign.exe -update``

## Checksums
``SHA256: $($hash.Hash.ToLower())  mekari-esign-windows-amd64.zip``

## Changelog
- [Add your changes here]
"@

$releaseNotesFile = Join-Path $DIST_DIR "RELEASE_NOTES.md"
$releaseNotes | Set-Content $releaseNotesFile

Write-Host "  Release notes template: $releaseNotesFile"
Write-Host ""
