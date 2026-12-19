param(
  [Parameter(Mandatory=$true, Position=0)]
  [ValidateSet("compress","review","recommend")]
  [string]$Skill,

  [Parameter(Mandatory=$true, Position=1)]
  [string]$Note,

  [string]$Yaml = "",
  [switch]$Quiet
)

# --- find yaml ---
if (-not $Yaml) {
  $candidates = @(
    (Join-Path $PSScriptRoot "reborn.yaml"),
    (Join-Path $PSScriptRoot "..\framework\reborn.yaml"),
    (Join-Path $PSScriptRoot "..\..\framework\reborn.yaml")
  )
  foreach ($c in $candidates) {
    if (Test-Path $c) { $Yaml = $c; break }
  }
}
if (-not $Yaml -or -not (Test-Path $Yaml)) {
  Write-Host "ERROR: reborn.yaml not found. Use -Yaml to specify." -ForegroundColor Red
  exit 1
}

$frameworkRoot = Split-Path -Parent (Resolve-Path $Yaml).Path

# --- read yaml ---
$yamlText = Get-Content $Yaml -Raw
$provider  = "ollama"
$baseUrl   = "http://localhost:11434/v1"
$modelName = "qwen3:4b"
$apiKeyEnv = ""

if ($yamlText -match '(?m)^\s{2}provider:\s*(\S+)')        { $provider  = $matches[1] }
if ($yamlText -match '(?m)^\s{2}base_url:\s*"([^"]+)"')   { $baseUrl   = $matches[1] }
if ($yamlText -match '(?m)^\s{2}model:\s*"([^"]+)"')      { $modelName = $matches[1] }
if ($yamlText -match '(?m)^\s{2}api_key_env:\s*"([^"]*)"'){ $apiKeyEnv = $matches[1] }

# --- find skill ---
$skillMap = @{
  "compress"  = "skill_compress.md"
  "review"    = "skill_review.md"
  "recommend" = "skill_recommend.md"
}
$skillFile = $skillMap[$Skill]
$skillPath = Join-Path $frameworkRoot "skills\$skillFile"
if (-not (Test-Path $skillPath)) {
  Write-Host "ERROR: skill not found: $skillPath" -ForegroundColor Red
  exit 1
}
$skillContent = Get-Content $skillPath -Raw -Encoding UTF8

# --- read note ---
if (-not (Test-Path $Note)) {
  Write-Host "ERROR: note not found: $Note" -ForegroundColor Red
  exit 1
}
$noteContent = Get-Content $Note -Raw -Encoding UTF8

# --- request ---
$headers = @{}
if ($apiKeyEnv -and (Test-Path "env:$apiKeyEnv")) {
  $k = (Get-Item "env:$apiKeyEnv").Value
  if ($k) { $headers["Authorization"] = "Bearer $k" }
}

$body = @{
  model    = $modelName
  messages = @(
    @{ role = "system"; content = $skillContent }
    @{ role = "user";   content = $noteContent }
  )
  stream = $false
} | ConvertTo-Json -Depth 6

if (-not $Quiet) {
  Write-Host "[provider: $provider | model: $modelName]" -ForegroundColor DarkGray
  Write-Host "[skill:    $skillFile]" -ForegroundColor DarkGray
  Write-Host "[note:     $Note]" -ForegroundColor DarkGray
  Write-Host ""
}

try {
  $response = Invoke-RestMethod `
    -Uri "$baseUrl/chat/completions" `
    -Method Post `
    -Headers $headers `
    -ContentType "application/json; charset=utf-8" `
    -Body ([System.Text.Encoding]::UTF8.GetBytes($body)) `
    -TimeoutSec 600

  $content = $response.choices[0].message.content
  if ($content) { Write-Host $content }
  else { Write-Host "(empty response)" }
} catch {
  Write-Host "ERROR: $($_.Exception.Message)" -ForegroundColor Red
  Write-Host ""
  Write-Host "Checklist:" -ForegroundColor Yellow
  Write-Host "  1. Is ollama running?  -> ollama serve"
  Write-Host "  2. Is model pulled?    -> ollama list"
  Write-Host "  3. Is base_url ok?     -> $baseUrl"
  exit 1
}