---
Nombre: 'Pegar imágenes en la terminal y en el explorador SFTP'
Estado: 'Por probar'
Estado desde: 2026-12-18
Resumen: 'Pegar una imagen en la terminal SSH subiéndola por SFTP y escribiendo su ruta, y copiar y pegar imágenes en el explorador SFTP.'
Decisiones: '[[ADR-0038 Portapapeles con imágenes y modo por sesión]]'
Bloqueada: []
Prueba: 'Pegar una captura en Claude Code y en Codex abiertos por SSH (Linux y Windows) desde escritorio y Android, y Pegar / Copiar imagen en el explorador SFTP'
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-17T17:35:00+01:00
Última modificación: 2026-12-18T15:10:00+01:00
---

# Pegar imágenes en la terminal y en el explorador SFTP

## Objetivo

Que pegar una imagen en una sesión de terminal la suba al destino y escriba su
ruta en la línea, sin pulsar Intro, para usarla con Claude Code, Codex o
cualquier orden. En el explorador SFTP, «Pegar» sube la imagen a la carpeta
abierta y «Copiar imagen» trae la de un archivo.


## Criterios de finalización

- La imagen va a una carpeta privada del destino y las antiguas se borran solas.
- Funciona en destinos Linux y Windows con SFTP.
- Comprobado que Claude Code y Codex toman la imagen de la ruta pegada.
- Sin SFTP, un aviso claro y nada escrito en la línea.

## Decisiones

- **Atajos en escritorio**: la terminal de escritorio no tenía ninguna forma de
  pegar. Pegan Ctrl+Mayús+V y Mayús+Insert, como en las terminales de Linux y
  en Windows Terminal; Ctrl+V solo sigue enviando `^V`, que usan bash
  (inserción literal), vim y otros. En Android pegan la tecla «Pegar» de la
  barra y el menú flotante, los mismos de siempre.
- **Qué se pega**: la imagen si lo copiado no tiene texto o el texto solo
  nombra el archivo de imagen copiado (algunos exploradores dan su ruta como
  texto); si hay texto de verdad (una tabla con su imagen), el texto.
- **Carpeta**: `~/.cache/titan-ssh/paste` (0700, archivos 0600) en Unix y
  `%LOCALAPPDATA%\titan-ssh\paste` en Windows (la canary, `titan-ssh-canary`).
  Se suben por SFTP sobre la conexión de la pestaña, sin agente, así que vale
  en cualquier nivel de resiliencia. Las de más de 24 h, según el reloj del
  servidor, se borran en el siguiente pegado.
- **Ruta escrita**: la nativa del destino, como pegado con corchetes (Claude
  Code y Codex solo reconocen la imagen en un pegado), sin Intro; con varios
  archivos, un pegado por ruta separados por un espacio. Se cita solo si hace
  falta (comillas simples en Unix, dobles en Windows).
- **Nombres**: `<AAAAMMDD-HHMMSS>-<4 letras>-image.png` en la carpeta privada e
  `imagen-<AAAA-MM-DD-HHMMSS>.png` al pegar en el explorador, en hora local.
- **Soltar archivos**: «portapapeles: arrastrar» reutiliza esta subida con
  `SessionTab.pasteFiles` / `pasteImage` (catálogo: [[TerminalPaste]]).
- **Copiar imagen**: png, jpg, gif, bmp y webp de hasta 64 MB; se pasa a PNG
  con los límites de ADR-0038.

## Verificación

- Tests: `PastedFilesTest` (carpeta, rutas, citas, nombres, borrado, pegado sin
  SFTP o sin conexión, elección texto/imagen) y `desktopTest` completo (600, 0
  fallos). Android compila.
- Destino Linux real (contenedor `tools/test-sshd`) y Windows 11 (VM de
  pruebas) con `TerminalPasteIntegrationTest`: la imagen llega entera a la
  carpeta, permisos 0700/0600 en Linux, ruta nativa escrita
  (`C:\Users\<usuario>\AppData\Local\titan-ssh\paste\…png` en Windows) y
  un archivo de hace dos días se borra en los dos.
- Claude Code 2.1.352 y Codex 0.178.0 en una PTY: el pegado con corchetes de
  una ruta de esa forma se convierte en `[Image #1]` y los dos responden
  «Red» al preguntarles el color de la imagen de prueba.
- Escritorio (banco en un KWin anidado con la terminal y el explorador reales
  contra el contenedor): Ctrl+Mayús+V con una imagen copiada escribe la ruta
  sin Intro; «Pegar» del explorador sube `imagen-…png`; «Copiar imagen» de un
  BMP deja en el portapapeles un PNG con los mismos píxeles; con el subsistema
  sftp desactivado sale el aviso rojo y no se escribe nada. Mayús+Insert no se
  pudo probar con la sonda (inyecta el Insert del teclado numérico).
- Android (emulador, build de debug, contra el contenedor): con una imagen
  copiada en Chrome, la tecla «Pegar» de la barra y «Paste» del menú flotante
  escriben la ruta y la imagen llega entera (600×400); un texto copiado de la
  terminal se sigue pegando como texto; «Copiar imagen» de un BMP y «Pegar» en
  la terminal suben un PNG con sus píxeles; «Pegar» del explorador crea
  `imagen-…png` en la carpeta abierta.
- Sin probar: el cliente de escritorio en Windows (la lectura del portapapeles
  es la de la fase 1, que el usuario ya probó allí), Mayús+Insert con un
  teclado real, Claude Code y Codex en un destino Windows (piden una cuenta
  iniciada en la VM), y pegar una imagen desde el portapapeles de Gboard (usa
  otro mecanismo, el contenido enriquecido del teclado, que la terminal no
  recibe).

## Cómo probarlo

**Dónde**: la canary, desde el commit que deje esta rama (`clip-terminal`) en
`main`. Escritorio (Linux o Windows) y Android. Destinos: uno Linux y uno
Windows con OpenSSH y SFTP, con Claude Code y Codex instalados y con sesión
iniciada.

**Pasos**

1. Abre una sesión de terminal a `<destino-linux>` y arranca `claude`.
2. Copia una captura en el cliente (recorte de pantalla, «Copiar imagen» de un
   navegador o un archivo de imagen copiado en el explorador de archivos).
3. Escritorio: pulsa **Ctrl+Mayús+V** (o Mayús+Insert) en la terminal.
   Android: la tecla **Pegar** de la barra, o mantén pulsado un hueco de la
   terminal y elige **Pegar** en el menú.
4. Debe aparecer `[Image #1]` en Claude Code sin enviarse. Escribe una pregunta
   sobre la imagen y envíala: debe describirla.
5. Repite con `codex`, y en `<destino-windows>` (la ruta será
   `C:\Users\<usuario>\AppData\Local\titan-ssh-canary\paste\…png`).
6. En una shell normal, `ls -l ` + pegar: la ruta del archivo en
   `~/.cache/titan-ssh-canary/paste/`, permisos `-rw-------`. Al día siguiente,
   otro pegado borra los de más de 24 h.
7. Copia texto y pega: se pega el texto, como siempre. Ctrl+V solo sigue
   llegando al programa (`^V`).
8. Explorador SFTP: con una imagen copiada, **[p] Pegar** crea
   `imagen-<fecha>-<hora>.png` en la carpeta abierta. Abre un `.png`/`.jpg` del
   destino, **Copiar imagen**, y pégalo en una app del cliente.
9. Sin SFTP (un destino con el subsistema `sftp` desactivado): pegar una imagen
   muestra un aviso rojo encima de la terminal y no escribe nada.

**Si falla**: versión de la canary, sistema del cliente y del destino, qué
se copió y una captura del aviso o de la línea. Nada del contenido del
portapapeles va a los registros.

## Resultado

Pegar una imagen en la terminal la sube por SFTP a una carpeta privada del
destino y escribe su ruta sin Intro ([[TerminalPaste]]); en escritorio la
terminal pega por fin con Ctrl+Mayús+V y Mayús+Insert. El explorador SFTP pega
imágenes en la carpeta abierta y copia la de un archivo. La subida la
reutiliza soltar archivos sobre la terminal.
