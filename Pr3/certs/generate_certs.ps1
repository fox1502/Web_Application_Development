# Генерація PKI для mTLS (Windows PowerShell). Потрібен openssl у PATH.
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

# 1. Root CA
openssl req -x509 -newkey rsa:2048 -nodes -keyout ca.key -out ca.crt -days 365 -subj "/CN=MyRootCA"

# 2. Сертифікат сервера (SAN: localhost, 127.0.0.1)
openssl req -newkey rsa:2048 -nodes -keyout server.key -out server.csr -subj "/CN=localhost"
"subjectAltName=DNS:localhost,IP:127.0.0.1" | Out-File -Encoding ascii server.ext
openssl x509 -req -in server.csr -CA ca.crt -CAkey ca.key -CAcreateserial -out server.crt -days 365 -extfile server.ext

# 3. Сертифікат клієнта
openssl req -newkey rsa:2048 -nodes -keyout client.key -out client.csr -subj "/CN=dispatcher-agent-01"
openssl x509 -req -in client.csr -CA ca.crt -CAkey ca.key -CAcreateserial -out client.crt -days 365

Remove-Item server.csr, client.csr, server.ext -ErrorAction SilentlyContinue
Write-Host "Сертифікати згенеровано в $PSScriptRoot"
