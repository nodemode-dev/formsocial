@echo off
setlocal
cd /d "%~dp0"

if not "%~1"=="" (
  go run ./cmd/formsocial %*
  exit /b %errorlevel%
)

if not exist web\node_modules (
  echo STOP: the web client packages are missing. Run: cd web ^&^& npm install
  exit /b 1
)

echo server      http://127.0.0.1:8760  (data in .\data)
echo dev client  http://localhost:5760  (open this one)

start "formsocial server" /b go run ./cmd/formsocial serve
cd web
npm run dev
