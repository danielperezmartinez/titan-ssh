---
Nombre: 'Soltar en la terminal SSH y el explorador SFTP'
Estado: 'Por probar'
Estado desde: 2026-12-18
Resumen: 'Soltar archivos o imágenes sobre una terminal SSH los sube por SFTP y escribe sus rutas como un pegado (pasteFiles de la fase 4 de ADR-0038); soltar solo texto lo pega. Sobre el explorador SFTP los sube a la carpeta abierta. En escritorio y en Android.'
Decisiones: 'Si lo soltado trae archivos y texto se usan los archivos. Las carpetas no se suben (ni a la terminal ni a SFTP) por ahora. En SFTP se sube a la carpeta abierta, no a la que queda bajo el punto.'
Bloqueada: []
Prueba: 'Arrastrar un archivo del gestor de archivos a una terminal SSH y al explorador SFTP, en escritorio y en Android'
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-18T13:00:00+01:00
Última modificación: 2026-12-21T16:00:00+01:00
---

# Soltar en la terminal SSH y el explorador SFTP

## Objetivo

Arrastrar un archivo sobre una terminal SSH para que un programa del destino
(Claude Code, por ejemplo) reciba su ruta, y sobre el explorador SFTP para
subirlo. Usa `SessionTab.pasteFiles` y `SftpBrowser.upload` de
[[Pegar imágenes en la terminal y en el explorador SFTP]]. Parte de
[[Arrastrar y soltar entre el cliente y el destino]].

## Criterios de finalización

- Terminal: archivos e imágenes → rutas escritas; texto → pegado.
- SFTP: subida a la carpeta abierta, con la bandeja de transferencias.
- Escritorio y Android (ventana flotante o pantalla partida), probados contra
  el sshd de pruebas.

## Verificación

- 2026-12-18, escritorio (KWin anidado, cliente con un arnés de
  `TerminalView`/`SftpView` contra el contenedor sshd de pruebas): arrastrar
  `desde-cliente.txt` desde una app GTK 4 sobre la terminal lo sube a
  `~/.cache/titan-ssh/paste/<fecha>-<id>-desde-cliente.txt` y escribe la ruta
  como pegado; sobre el explorador SFTP lo sube a la carpeta abierta (bandeja:
  «subido»). Contenido comprobado en el contenedor.
- 2026-12-18, emulador Pixel 9 Pro XL (Android 17), build de debug de la rama:
  arrastrar un archivo desde «Archivos» (ventana flotante) sobre la terminal lo
  sube y escribe la ruta; sobre el explorador SFTP lo sube a `proyecto/`.
  Contenido comprobado en el contenedor.
- `:shared:desktopTest` y `:shared:compileAndroidMain` en verde.

## Cómo probarlo

**Dónde:** la canary desde el commit `6794f6b` de `main` (o posterior); app de
escritorio en Linux o Windows y app de Android, contra cualquier destino SSH
con SFTP.

1. Escritorio: abrir una sesión de terminal. Arrastrar un archivo desde el
   explorador de archivos y soltarlo sobre la terminal.
   - Debe aparecer «Subiendo el archivo al destino…» y después la ruta
     `~/.cache/titan-ssh/paste/…-<nombre>` escrita en la línea, sin Intro.
2. Soltar un texto seleccionado en un navegador sobre la terminal: se pega
   tal cual.
3. Abrir una sesión SFTP, entrar en una carpeta y soltar ahí un archivo: se
   sube a esa carpeta y aparece en la bandeja.
4. Android: abrir la terminal, poner «Archivos» en pantalla partida o en
   ventana flotante, mantener pulsado un archivo hasta que se seleccione y
   arrastrarlo sobre la terminal; repetir sobre una sesión SFTP.

Si falla: captura de pantalla, sistema del cliente y del destino, y qué se
soltó (tipo de archivo, desde qué app).

## Resultado

Hecho el modificador común `acceptDrops` (AWT en escritorio,
`dragAndDropTarget` con `requestDragAndDropPermissions` en Android) y
enganchado a `TerminalView` y `SftpView`.
