# Testa o túnel (sync/internal/tunel) com o ssh que vem no Windows, contra um servidor SSH neste mesmo
# computador. Cria um usuário e muda o SSH: rode só numa máquina descartável, como a do GitHub.
$ErrorActionPreference = 'Stop'
if (-not $env:CI) { throw 'Este teste muda o SSH do computador. Rode só no GitHub Actions.' }

if (-not (Get-Service sshd -ErrorAction SilentlyContinue)) {
  Add-WindowsCapability -Online -Name OpenSSH.Server~~~~0.0.1.0 | Out-Null
}
& "$env:SystemRoot\System32\OpenSSH\ssh.exe" -V

# O mesmo nome que scripts/acesso-ssh.sh cria no servidor de verdade.
$senha = ConvertTo-SecureString ([guid]::NewGuid().ToString() + 'aA1!') -AsPlainText -Force
New-LocalUser conceito-nuvem -Password $senha | Out-Null

$pasta = "$env:ProgramData\ssh"
New-Item -ItemType Directory -Force $pasta | Out-Null
$chaves = "$pasta\chaves-do-teste"
New-Item -ItemType File -Force $chaves | Out-Null
icacls $chaves /inheritance:r /grant 'SYSTEM:F' /grant 'Administrators:F' | Out-Null
@"
Port 2222
PasswordAuthentication no
AuthorizedKeysFile __PROGRAMDATA__/ssh/chaves-do-teste
PermitOpen 127.0.0.1:18080
"@ | Set-Content -Encoding ascii "$pasta\sshd_config"
Restart-Service sshd

$env:CONCEITO_SSH_DESTINO = '127.0.0.1:2222'
$env:CONCEITO_SSH_CHAVES = $chaves
go test -count=1 -v ./internal/tunel
if ($LASTEXITCODE) {
  Get-WinEvent -LogName OpenSSH/Operational -MaxEvents 30 -ErrorAction SilentlyContinue | ForEach-Object Message
  exit $LASTEXITCODE
}
if (Get-Process ssh -ErrorAction SilentlyContinue) { throw 'sobrou um ssh aberto' }
