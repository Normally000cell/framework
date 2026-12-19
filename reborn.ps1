param([string]$Cmd="check",[string]$Vault=".")
$failKW = @("Failed","failed","wrong","Wrong")
function Get-Notes($v){
  Get-ChildItem -Path $v -Recurse -Filter *.md | Where-Object { $_.FullName -notmatch '\\Sources\\' }
}
switch($Cmd){
 "check" {
   $ns = Get-Notes $Vault; $names=@{}; $total=0
   foreach($n in $ns){ $names[$n.BaseName]=$true; $c=Get-Content $n.FullName -Raw; $total += [regex]::Matches($c,'\[\[([^\]|#]+)').Count }
   $red=0
   foreach($n in $ns){ $c=Get-Content $n.FullName -Raw; foreach($m in [regex]::Matches($c,'\[\[([^\]|#]+)')){ if(-not $names[$m.Groups[1].Value.Trim()]){ $red++ } } }
   Write-Host "notes $($ns.Count) | links $total | red $red"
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
 default { Write-Host "Usage: .\reborn.ps1 check|compress|topics [vault]" }
}