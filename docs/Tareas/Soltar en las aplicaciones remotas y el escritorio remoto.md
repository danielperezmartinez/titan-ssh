---
Nombre: 'Soltar en las aplicaciones remotas y el escritorio remoto'
Estado: 'Por probar'
Estado desde: 2026-12-18
Resumen: 'Soltar texto, imágenes y archivos del cliente (escritorio o Android) sobre una ventana de app remota o el escritorio remoto: el agente los sube por trozos a una carpeta privada del destino y los suelta con un arrastre real en KDE Wayland; en wlroots, X11, GNOME y Windows los deja por ahora en Descargas.'
Decisiones: 'Límite de 1 GiB por soltado y respaldo en Descargas (elegidos por el usuario). Inyección en wlroots, X11 y Windows y la prueba en Android de apps y escritorio remotos pasan a [[Inyectar soltados en wlroots, X11 y Windows]].'
Bloqueada: []
Prueba: 'Arrastrar un archivo del cliente a Dolphin o a un chat de una app remota en KDE, y al escritorio remoto'
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-18T13:00:00+01:00
Última modificación: 2026-12-21T16:00:00+01:00
---

# Soltar en las aplicaciones remotas y el escritorio remoto

## Objetivo

Arrastrar desde el Explorador, Dolphin o un navegador del cliente a una app
remota (el chat de una app, una carpeta de Dolphin) y que esta lo reciba como
si se hubiera soltado allí. Parte de
[[Arrastrar y soltar entre el cliente y el destino]].

## Criterios de finalización

- Protocolo: tramas `APPS_DROP*` (tipos 60–64), apps versión 7, bit 3 de
  `APPS_HELLO`, bit 2 de `SCREEN_HELLO` y de `APPS_READY`, con tests en Go y
  en Kotlin.
- Agente: subida por trozos a la carpeta de soltados, limpieza de 24 h, límite
  de 1 GiB, inyección en KDE Wayland (apps y escritorio) y respaldo en
  Descargas en los demás destinos.
- Cliente de escritorio: soltar sobre una ventana de app remota y sobre el
  escritorio remoto, con progreso y avisos. Android: el mismo soltado sobre la
  ventana de app remota y la vista del escritorio.
- El resto de destinos, en [[Inyectar soltados en wlroots, X11 y Windows]].

## Verificación

- 2026-12-18, prueba de viabilidad en KWin 6 anidado: el agente suelta un
  archivo y un texto sobre una app GTK 4 con una superficie `layer-shell`
  transparente, `fake_input` y `start_drag`; sobre el escritorio vacío acaba
  en «rechazado».
- 2026-12-18, `titan-appsprobe` → agente → KWin anidado: archivo, texto,
  archivo con texto y rechazo en la barra de título; la conexión con KWin
  aguanta soltados seguidos. Dolphin enseña su menú «Mover / Copiar /
  Enlazar aquí» y «Copiar aquí» copia el archivo con su contenido.
- 2026-12-18, de extremo a extremo con la interfaz real: un segundo KWin
  anidado con el cliente de escritorio (ventanas remotas de Dolphin) y una app
  GTK 4 como origen. Un arrastre real sobre la ventana remota sube el archivo
  (progreso 0 → 36 bytes), Dolphin enseña su menú en ese punto y «Mover aquí»
  lo deja en su carpeta. Una carpeta con subcarpetas llega entera.
- Escritorio remoto: tests del servidor `--screen` (`TestServeLetsADropGoOnTheDesktop`,
  respuesta sin carpeta de soltados). **Sin probar de extremo a extremo**:
  en KDE el banco anidado no tiene el portal de escritorio remoto. El
  soltado usa el mismo `kwin.Conn.Drop` que las apps; lo nuevo es pasar del
  píxel del marco al punto del escritorio con `locate` del portal.
- `go test -race` de `drop`, `apps`, `screen`, `protocol`, `wayland` y
  `kwin`; compilación cruzada a Windows y macOS; `:shared:desktopTest`.
- Visto una vez y no reproducido: al cerrar el cliente, `titan-appsprobe`
  acabó con «protocol error … invalid object 0» después de una sesión con
  capturas fallidas (antes del arreglo del evento `selection`). Tres sesiones
  posteriores con capturas, sin captura y con el cliente real cerraron bien.

## Cómo probarlo

**Dónde:** la canary desde el commit `6794f6b` de `main` (o posterior). Cliente
de escritorio (Linux o Windows) y destino Linux con KDE Plasma 6 en Wayland,
con el agente de la rama (canary) instalado. Sesión con el portapapeles en
automático o manual.

1. Abrir una sesión de aplicaciones remotas con Dolphin publicado.
2. Arrastrar un archivo desde el explorador del cliente y soltarlo dentro de
   una carpeta de la ventana remota de Dolphin.
   - Abajo a la izquierda sale el progreso; al acabar, Dolphin pregunta
     «Mover / Copiar / Enlazar aquí». «Copiar aquí» deja el archivo.
3. Soltar una carpeta del cliente: llega entera.
4. Soltar sobre la barra de título: aviso «La app del destino no acepta…».
5. Escritorio remoto (KDE): soltar un archivo sobre una carpeta de Dolphin
   en la vista del escritorio. En GNOME, X11 o Windows debe salir «Este
   destino no admite soltar en sus ventanas: está en <Descargas>» y el
   archivo debe estar en esa carpeta.

Si falla: el aviso exacto, `TITAN_AGENT_DEBUG=1` en el agente (sus registros
no llevan contenido ni nombres) y una captura.

## Resultado

Agente: paquete `drop` (receptor por trozos, carpeta de soltados, respaldo en
Descargas), `wayland.Drop` y su uso desde `apps` (KDE) y desde `--screen`
(KDE por KWin). Cliente: `RemoteDrop`, `acceptDrops` sobre las ventanas
remotas (escritorio y Android) y la vista del escritorio remoto, con barra
de progreso en escritorio.
