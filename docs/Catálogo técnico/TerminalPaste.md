---
Nombre: "TerminalPaste"
Tipo: "Servicio"
Área: "Terminal"
Feature: "Terminal"
Estado: "Vigente"
Ámbito: "Feature"
Fuente: "shared/src/commonMain/kotlin/io/github/danielperezmartinez/titanssh/terminal/PastedFiles.kt"
Entrada pública: "io.github.danielperezmartinez.titanssh.terminal"
Resumen: "Pegar imágenes y archivos en la línea de una terminal (ADR-0038): cada uno sube por SFTP, sobre la propia conexión de la pestaña (SessionTab.paste, liveSession), a una carpeta privada del usuario en el destino (PasteTarget.folder: ~/.cache/titan-ssh[-canary]/paste con 0700 y archivos 0600 en Unix, %LOCALAPPDATA%\\titan-ssh[-canary]\\paste en Windows) con nombre <fecha local>-<4 letras>-<original o image.png>, borra los de más de 24 h según el reloj del servidor y escribe su ruta nativa como pegado con corchetes, sin Intro, con un espacio entre varias (PasteTarget.quoted cita solo si hace falta). Sin conexión o sin SFTP no escribe nada y deja el aviso en notice (PasteNotice), que TerminalView pinta encima de la terminal. readClipboardPaste decide qué pega el portapapeles: la imagen si no hay texto o el texto solo nombra el archivo de imagen copiado (pastesImage), si no el texto. API para soltar archivos: SessionTab.pasteFiles(List<UploadSource>) y pasteImage(png), que devuelven las rutas; BytesUploadSource sube bytes en memoria."
Última modificación: 2026-12-18T15:00:00+01:00
---

# TerminalPaste

Después de descubrir esta pieza en el catálogo, consulta como fuente de verdad
[PastedFiles.kt](../../shared/src/commonMain/kotlin/io/github/danielperezmartinez/titanssh/terminal/PastedFiles.kt).

Colaboradores:

- Lee el portapapeles del dispositivo con `LocalClipboard` ([[RemoteClipboard]]).
- Sube por el `SshSftp` de la conexión de la pestaña de [[SessionManager]].
- Escribe con `TerminalKeys.paste` ([[TerminalKeys]]).
- La usan [[TerminalView]] (Ctrl+Mayús+V, Mayús+Insert, la tecla «Pegar» de
  la barra y el menú flotante de Android) y soltar archivos sobre la terminal.

Llega con [[Pegar imágenes en la terminal y en el explorador SFTP]].
