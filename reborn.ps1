param(
  [Parameter(Position=0, Mandatory=$true)]
  [ValidateSet("check","lint","compress","topics","recommend","books","ask")]
  [string]$Cmd,
  [Parameter(Position=1)]
  [string]$SubCmd,
  [Parameter(Position=2)]
  [string]$Note,
  [string]$Vault = ".",
  [string]$Yaml = ""
)

# failKW: match keywords for "failure narrative". Chinese entries are for
# detecting legacy notes that were written before the English-only rule.
$failKW = @("Failed","failed","wrong","Wrong","失败","行不通","不通","走不通")

function Get-Notes($v){
  Get-ChildItem -Path $v -Recurse -Filter *.md | Where-Object { $_.FullName -notmatch '\\Sources\\' }
}

function Find-Yaml {
  if ($Yaml) { return $Yaml }
  $candidates = @(
    (Join-Path $PSScriptRoot "reborn.yaml"),
    (Join-Path $Vault "Tools\reborn.yaml"),
    (Join-Path $Vault "..\framework\reborn.yaml")
  )
  foreach ($c in $candidates) {
    if (Test-Path $c) { return (Resolve-Path $c).Path }
  }
  return $null
}

switch($Cmd){
  "check" {
    $ns = Get-Notes $Vault; $names=@{}; $total=0
    foreach($n in $ns){ $names[$n.BaseName]=$true; $c=Get-Content $n.FullName -Raw; $total += [regex]::Matches($c,'\[\[([^\]|#]+)').Count }
    $red=0
    foreach($n in $ns){ $c=Get-Content $n.FullName -Raw; foreach($m in [regex]::Matches($c,'\[\[([^\]|#]+)')){ if(-not $names[$m.Groups[1].Value.Trim()]){ $red++ } } }
    Write-Host "notes $($ns.Count) | links $total | red $red"
  }
  "lint" {
    $ns = Get-Notes $Vault; $bad=0
    foreach($n in $ns){
      if($n.FullName -match '\\Sources\\'){ continue }
      $c=Get-Content $n.FullName -Raw
      if($c -match 'reborn-lint:ignore'){ continue }
      foreach($m in [regex]::Matches($c,'(?m)^>\s*\[!([A-Za-z]+)\]')){
        if($m.Groups[1].Value -match '[\u4e00-\u9fff]'){ Write-Host "[lint] $($n.BaseName): $($m.Value)"; $bad++ }
      }
    }
    Write-Host "lint done, $bad issue(s)"
  }
  "compress" {
    $rows=@()
    foreach($n in (Get-Notes $Vault)){
      if($n.FullName -match '\\Meta\\|\\Comments\\' -or $n.BaseName -eq 'Preface'){ continue }
      $c=Get-Content $n.FullName -Raw; $score=0; $rs=@()
      if($c -match 'Proof|证明'){ $score+=2; $rs+="has-proof" }
      $has=$false; foreach($k in $failKW){ if($c -match [regex]::Escape($k)){ $has=$true } }
      if(-not $has){ $score+=3; $rs+="no-failure-narrative" }
      if([regex]::Matches($c,'\[\[([^\]|#]+)').Count -lt 3){ $score+=2; $rs+="outlinks<3" }
      $rows += [pscustomobject]@{Name=$n.BaseName;Score=$score;Reason=($rs -join '; ')}
    }
    $rows | Sort-Object Score -Descending | Select-Object -First 10 | Format-Table -AutoSize
  }
  "topics" {
    $ns = Get-Notes $Vault; $names=@{}; foreach($n in $ns){ $names[$n.BaseName]=$true }
    $set=@{}
    foreach($n in $ns){ $c=Get-Content $n.FullName -Raw; foreach($m in [regex]::Matches($c,'\[\[([^\]|#]+)')){ $t=$m.Groups[1].Value.Trim(); if(-not $names[$t]){ $set[$t]=$true } } }
    Write-Host "topic candidates (red links):"; $set.Keys | Sort-Object | ForEach-Object { Write-Host " - $_" }
  }
  "recommend" {
    Write-Host "recommend loop: topic -> retrieve from Sources -> bridge -> 1 jump + 3 expand"
    $ns = Get-Notes $Vault; $names=@{}; foreach($n in $ns){ $names[$n.BaseName]=$true }
    $set=@{}
    foreach($n in $ns){ $c=Get-Content $n.FullName -Raw; foreach($m in [regex]::Matches($c,'\[\[([^\]|#]+)')){ $t=$m.Groups[1].Value.Trim(); if(-not $names[$t]){ $set[$t]=$true } } }
    Write-Host "topics:"; $set.Keys | Sort-Object | ForEach-Object { Write-Host "  * $_" }
    $books = @()
    if(Test-Path (Join-Path $Vault "Sources")){
      $books = Get-ChildItem -Path (Join-Path $Vault "Sources") -Recurse -Filter *.md | ForEach-Object { $_.BaseName }
    }
    Write-Host "library index ($($books.Count)):"
    $books | ForEach-Object { Write-Host "  - $_" }
  }
  "books" {
    $p = Join-Path $Vault "Reading\books.csv"
    if(-not (Test-Path $p)){ Write-Host "books.csv not found"; exit 1 }
    $lines = Get-Content $p | Select-Object -Skip 1
    foreach($ln in $lines){
      if($ln.Trim() -eq ''){ continue }
      $cols = $ln -split ','
      if($cols.Count -lt 4){ continue }
      Write-Host "---"
      Write-Host "title: $($cols[0])"
      Write-Host "author: $($cols[1])"
      Write-Host "isbn: $($cols[2])"
      Write-Host "query: $($cols[3])"
      Write-Host "Return: metadata check / sibling alternatives / chapter summary. Do NOT provide download links."
    }
  }
  "ask" {
    if(-not $SubCmd -or -not $Note){
      Write-Host "Usage: reborn ask <compress|review|recommend> <note.md>"
      exit 1
    }
    $yamlPath = Find-Yaml
    if(-not $yamlPath){ Write-Host "ERROR: reborn.yaml not found"; exit 1 }
    $frameworkRoot = Split-Path -Parent $yamlPath
    $yamlText = Get-Content $yamlPath -Raw
    $provider="ollama"; $baseUrl="http://localhost:11434/v1"; $modelName="qwen3:4b"; $apiKeyEnv=""
    if($yamlText -match '(?m)^\s{2}provider:\s*(\S+)')        { $provider=$matches[1] }
    if($yamlText -match '(?m)^\s{2}base_url:\s*"([^"]+)"')   { $baseUrl=$matches[1] }
    if($yamlText -match '(?m)^\s{2}model:\s*"([^"]+)"')      { $modelName=$matches[1] }
    if($yamlText -match '(?m)^\s{2}api_key_env:\s*"([^"]*)"'){ $apiKeyEnv=$matches[1] }
    $skillPath = Join-Path $frameworkRoot "SKILLS.md"
    if(-not (Test-Path $skillPath)){ Write-Host "ERROR: SKILLS.md not found"; exit 1 }
    $skillsAll = Get-Content $skillPath -Raw -Encoding UTF8
    $sectionRe = "(?ms)^## skill_$SubCmd.*?(?=^## skill_|\z)"
    if($skillsAll -notmatch $sectionRe){ Write-Host "ERROR: skill $SubCmd not found in SKILLS.md"; exit 1 }
    $skillBody = $matches[0]
    if(-not (Test-Path $Note)){ Write-Host "ERROR: note not found: $Note"; exit 1 }
    $noteContent = Get-Content $Note -Raw -Encoding UTF8
    $headers = @{}
    if($apiKeyEnv -and (Test-Path "env:$apiKeyEnv")){ $k = (Get-Item "env:$apiKeyEnv").Value; if($k){ $headers["Authorization"]="Bearer $k" } }
    $body = @{ model=$modelName; messages=@(@{role="system";content=$skillBody},@{role="user";content=$noteContent}); stream=$false } | ConvertTo-Json -Depth 6
    Write-Host "[$provider | $modelName | skill_$SubCmd | $Note]" -ForegroundColor DarkGray
    try {
      $r = Invoke-RestMethod -Uri "$baseUrl/chat/completions" -Method Post -Headers $headers -ContentType "application/json; charset=utf-8" -Body ([System.Text.Encoding]::UTF8.GetBytes($body)) -TimeoutSec 600
      Write-Host $r.choices[0].message.content
    } catch {
      Write-Host "ERROR: $($_.Exception.Message)" -ForegroundColor Red
      exit 1
    }
  }
}