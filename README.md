# Folio — Windows & Android

Empacotamento desktop (Windows) e mobile (Android) **100% offline** do projeto [`proclus381/folio`](https://github.com/proclus381/folio) (commit base `a158af0`).

## Downloads

Baixe os binários prontos diretamente na aba [**Releases**](../../releases):

- **`Folio.exe`** — Windows x64 (`43 MB`), portátil, com WebView2 embutido (fallback automático para Edge/Chrome/Brave em modo `--app=`).
- **`Folio.apk`** — Android 7.0+ (`minSdk 24`, `targetSdk 35`, `33 MB`), `v1.0.1`, sem permissão de internet.

## Estrutura do repositório

- `web/` — Código web estático do Folio (HTML, CSS, JS ES modules, Three.js, PDF.js, pdf-lib, fontes e texturas) com correções de sanitização XSS aplicadas.
- `windows/` — Wrapper em Go (`github.com/jchv/go-webview2`) que embute `web/` via `//go:embed` e serve localmente em `127.0.0.1` para preservar `IndexedDB`/`localStorage`.
- `android/` — Wrapper nativo em Java (`WebView` com `shouldInterceptRequest` em `https://appassets.androidplatform.net/?dev`, seletor de arquivos SAF e ponte de exportação em chunks).

## Alterações em relação ao upstream (`proclus381/folio`)

- **Sanitização XSS:**
  - `web/js/ui-panel.js` — `esc()` aplicado em `nums.name(page)` e `nums.name(meta.pages)`.
  - `web/js/ui.js` — `esc(page)` aplicado em `setFinger(page)`.
  - `web/js/main.js` — mensagem de erro de inicialização agora usa `createElement('p')` + `textContent`.
- **Android `v1.0.1` (`versionCode 2`):**
  - `setContentView(root)` agora roda antes de `applySystemBarsAndInsets(root)`, evitando `NullPointerException` em `PhoneWindow.getInsetsController()` no Android 11+ / One UI 9.0.
  - Inicialização do `WebView` protegida por `try/catch` com tela de erro visível.
  - Handler `onRenderProcessGone` com guarda `API >= 26`.

## Como compilar

### Windows (`Folio.exe`)

```bash
rsync -a ../web/ windows/web/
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
