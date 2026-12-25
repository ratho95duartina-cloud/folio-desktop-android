# Folio — Windows & Android

Empacotamento desktop (Windows) e mobile (Android) **100% offline** do projeto [`proclus381/folio`](https://github.com/proclus381/folio) (commit base `a158af0`).

## Downloads

Baixe os binários prontos diretamente na aba [**Releases**](../../releases):

- **`Folio.exe`** — Windows x64 (`43 MB`, `v1.0.2`), portátil, com WebView2 embutido (fallback automático para Edge/Chrome/Brave em modo `--app=`).
- **`Folio.apk`** — Android 7.0+ (`minSdk 24`, `targetSdk 35`, `33 MB`, `v1.0.2`), sem permissão de internet.

## Alterações implementadas (`v1.0.2`)

### Segurança (`web/`)
- **Sanitização XSS:**
  - `web/js/ui-panel.js` — `esc()` em `nums.name(page)` e `nums.name(meta.pages)`.
  - `web/js/ui.js` — `esc(page)` em `setFinger(page)`.
  - `web/js/main.js` — erro de inicialização usando `createElement('p')` + `textContent`.
- **Proteção contra zip bomb:**
  - `web/js/zip.js` — limite de streaming em `DecompressionStream('deflate-raw')` (`256 MiB` por entrada, `1 GiB` total).
  - `web/js/type/markup.js` — limite de streaming em EPUB (`64 MiB` por entrada, `256 MiB` total).

### Android (`android/`, `v1.0.2` / `versionCode 3`)
- **Compatibilidade One UI 9.0 / Android 17:** `setContentView(root)` antes de `applySystemBarsAndInsets(root)`, `try/catch` na inicialização do `WebView` e `onRenderProcessGone`.
- **Predictive Back (`OnBackInvokedCallback`):** substituiu `onBackPressed()` depreciado; botão Voltar fecha popovers, painéis, peek e livros abertos (`window.folio.handleBack()`) antes de sair do app.
- **APIs modernas de barras do sistema:** removidos `setStatusBarColor`, `setNavigationBarColor` e `setDatabaseEnabled` depreciados.
- **Associação de arquivos e compartilhamento:** `ACTION_VIEW` (`.pdf`, `.epub`, `.txt`, `.md`), `ACTION_SEND` e `ACTION_SEND_MULTIPLE` com suporte a `onNewIntent`.
- **Seletor de pastas nativo:** `ACTION_OPEN_DOCUMENT_TREE` com varredura recursiva de `.pdf`, `.epub`, `.txt` e `.md`.

### Windows (`windows/`, `v1.0.2`)
- **Persistência de janela:** salva e restaura tamanho e posição em `%LOCALAPPDATA%\Folio\window.json`.
- **Associação de arquivos (`.pdf`, `.epub`, `.txt`, `.md`):**
  - Aceita arquivos passados por linha de comando / duplo clique e encaminha via IPC local (`/__folio_inbox`) para a instância já aberta.
  - Flags `--register-files` e `--unregister-files` (em `HKCU`, sem precisar de administrador).
- **Instaladores incluídos:**
  - `windows/Instalar_Folio.ps1` — instalador PowerShell sem dependências (instala em `%LOCALAPPDATA%\Programs\Folio`, cria atalhos e associa arquivos).
  - `windows/installer.iss` — template para Inno Setup 6 (`Folio-Setup-1.0.2.exe`).

## Como compilar

### Windows (`Folio.exe`)

```bash
rsync -a web/ windows/web/
cd windows
go test -v ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-H windowsgui -s -w" -o ../Folio.exe .
```

### Android (`Folio.apk`)

Requer Java 11+, Android SDK (`platforms/android-35` e `build-tools/35.0.0`):

```bash
mkdir -p android/assets/web
rsync -a web/ android/assets/web/
./android/build.sh ./Folio.apk
```

O script gera uma keystore local (`android/folio-android.jks`, ignorada pelo `.gitignore`) na primeira execução.
