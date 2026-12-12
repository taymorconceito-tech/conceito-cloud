# Usa o instalador como uma pessoa usaria, pela janela, numa máquina descartável do GitHub.
# Uso: testar-instalador.ps1 <instalador.exe> <pasta das fotos>
param([string]$Instalador, [string]$Fotos)
$ErrorActionPreference = 'Stop'
if (-not $env:CI) { throw 'Só na máquina de testes: este script desinstala o programa.' }
New-Item -ItemType Directory -Force $Fotos | Out-Null
Add-Type -AssemblyName System.Windows.Forms, System.Drawing

function Fotografar($nome) {
  $r = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
  $b = New-Object System.Drawing.Bitmap $r.Width, $r.Height
  $g = [System.Drawing.Graphics]::FromImage($b)
  $g.CopyFromScreen($r.Location, [System.Drawing.Point]::Empty, $r.Size)
  $b.Save((Join-Path $Fotos "$nome.png"))
}

function Esperar($oque, $segundos, [scriptblock]$f) {
  $limite = (Get-Date).AddSeconds($segundos)
  while ((Get-Date) -lt $limite) {
    $r = & $f
    if ($r) { return $r }
    Start-Sleep -Milliseconds 300
  }
  Fotografar 'falha'
  throw "Não aconteceu: $oque"
}

$vistas = @{}
# Endereço da janela mais nova, tirado da linha de comando do navegador.
function NovaJanela($oque) {
  Esperar $oque 60 {
    foreach ($p in Get-CimInstance Win32_Process -Filter "Name='msedge.exe'") {
      if ($p.CommandLine -match '--app=(http://127\.0\.0\.1:\d+)/#(\w+)' -and -not $vistas[$Matches[1]]) {
        $vistas[$Matches[1]] = $true
        return @{ Base = $Matches[1]; Senha = $Matches[2] }
      }
    }
  }
}

function Pedir($janela, $acao) {
  $r = Invoke-RestMethod -Method Post -Uri "$($janela.Base)/acao" -Headers @{ 'X-Senha' = $janela.Senha } -Body (@{ acao = $acao } | ConvertTo-Json)
  if ($r.erro) { throw "$acao deu erro: $($r.erro)" }
}

# Vale também se a página não carregar, então conta as ligações do Edge com o programa.
function Carregou($janela) {
  $porta = [int]($janela.Base -split ':')[-1]
  Esperar 'a página carregar no Edge' 60 { Get-NetTCPConnection -RemotePort $porta -State Established -ErrorAction SilentlyContinue }
  Start-Sleep 2
}

$programa = "$env:LOCALAPPDATA\ConceitoCloud\conceito-sync.exe"
$chave = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\ConceitoCloud'

$p1 = Start-Process $Instalador -PassThru
Write-Host 'abriu o instalador'
$j = NovaJanela 'a janela do instalador'
Carregou $j | Out-Null
Fotografar '1-instalar'
Pedir $j 'instalar'
Esperar 'o instalador terminar' 20 { $p1.HasExited } | Out-Null
if (-not (Test-Path $programa)) { throw 'o programa não foi copiado' }

Write-Host 'instalou'
$j2 = NovaJanela 'a janela do programa instalado'
Carregou $j2 | Out-Null
Fotografar '2-conectar'
if (-not (Get-Process conceito-sync -ErrorAction SilentlyContinue)) { throw 'o programa instalado não está aberto' }
Write-Host "Instalada: $((Get-ItemProperty $chave).DisplayVersion)"

# Fecha a janela: sem conta, o programa termina.
Get-Process msedge -ErrorAction SilentlyContinue | Stop-Process -Force
Esperar 'o programa terminar com a janela fechada' 20 { -not (Get-Process conceito-sync -ErrorAction SilentlyContinue) } | Out-Null

# Pelo comando que o Windows usa em "Aplicativos instalados".
$comando = (Get-ItemProperty $chave).UninstallString
if ($comando -ne "`"$programa`" desinstalar") { throw "comando de desinstalar errado: $comando" }
Start-Process $programa 'desinstalar' # sem esperar: a janela fica aberta até o clique
Write-Host 'pediu para remover'
$j3 = NovaJanela 'a janela de remover'
Carregou $j3 | Out-Null
Fotografar '3-remover'
Pedir $j3 'remover'
Start-Sleep 2
Fotografar '4-removida'
if (Test-Path $programa) { throw 'o programa ficou' }
if (Test-Path $chave) { throw 'a entrada em Aplicativos instalados ficou' }
Write-Host 'Instalou, abriu e removeu.'
