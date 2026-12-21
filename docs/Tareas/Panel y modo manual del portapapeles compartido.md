---
Nombre: 'Panel y modo manual del portapapeles compartido'
Estado: 'Por probar'
Estado desde: 2026-12-18
Resumen: 'Modo automático, manual o desactivado del portapapeles en cada sesión, y un panel para elegir qué se envía al destino y qué se trae.'
Decisiones: '[[ADR-0038 Portapapeles con imágenes y modo por sesión]]. Atajos Ctrl+Alt+Mayús+C (panel) y Ctrl+Alt+Mayús+V (enviar y pegar), en el espacio Ctrl+Alt de la app. Modo manual con el flag AppsClipManual de APPS_HELLO y AppsReadyClipManual en APPS_READY; un agente sin él no comparte nada en manual. Campo nuevo clipboardMode, migrado sin cambiar la versión.'
Bloqueada: []
Prueba: 'En una sesión de apps remotas en modo manual: abrir el panel con Ctrl+Alt+Mayús+C (en Android, [clip]), traer lo copiado en el destino y enviar y pegar una captura con Ctrl+Alt+Mayús+V; Ctrl+V solo pega lo del destino'
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-17T17:35:00+01:00
Última modificación: 2026-12-18T16:30:00+01:00
---

# Panel y modo manual del portapapeles compartido

## Objetivo

Que el usuario pueda decidir qué cruza entre los dos equipos: el ajuste
«Compartir el portapapeles» pasa a tres modos, y un panel enseña lo copiado en
cada lado con «Pegar en el host» y «Traer a este PC».


## Criterios de finalización

- Ajuste por sesión con los tres modos; las sesiones guardadas conservan su comportamiento.
- En manual, Ctrl+V pega lo del destino y nada cruza sin elegirlo en el panel.
- El panel se abre desde la ventana remota con un atajo que no choque con las terminales.
- Otro atajo envía y pega de una vez.

## Decisiones

- Modelo: `enum ClipboardMode { AUTO, MANUAL, OFF }` en `AppsSettings.clipboardMode`
  (por defecto `AUTO`) y `DesktopSettings.clipboardMode` (por defecto `MANUAL`).
  `ConfigMigration` convierte el antiguo `apps.clipboard` (`true` → `AUTO`,
  `false` → `OFF`) sin subir la versión: una app anterior que lea el documento
  ignora el campo nuevo y comparte, como hacía. En `OFF` no se crea
  `RemoteClipboard` y el HELLO no pide portapapeles.
- Protocolo (acordado con «portapapeles: escritorio remoto», que hizo el
  agente en `agent/internal/clip`): flag `AppsClipManual` (bit 2) de
  `APPS_HELLO`; con él el agente no manda el texto copiado en el destino, lo
  ofrece (`APPS_CLIP_OFFER` con tipo, id y tamaño) y lo guarda hasta la
  siguiente copia; el cliente lo pide por trozos (`APPS_CLIP_GET`/`DATA`), como
  las imágenes. `APPS_READY` responde `AppsReadyClipManual`. Con un agente que
  no lo dice, una sesión manual no comparte nada y avisa de actualizarlo. El
  escritorio remoto usa las mismas tramas por su conexión.
- En manual el cliente no ofrece nada al entrar en una ventana; «Pegar en el
  host» hace la oferta y solo eso puede pegar el destino (lo copiado aquí
  después ya no). Lo copiado en el destino se ve como tipo y tamaño hasta
  «Traer».
- Atajos en la ventana remota: **Ctrl+Alt+Mayús+C** abre y cierra el panel y
  **Ctrl+Alt+Mayús+V** envía y pega (oferta y Ctrl+V al destino). Van con
  Ctrl+Alt como Ctrl+Alt+Intro y Ctrl+Alt+Mayús+H, y dejan libres los
  Ctrl+Mayús+C/V de las terminales.
- El panel (`ClipboardPanel`, común) en escritorio es una ventana pequeña
  siempre encima (las ventanas remotas pueden ser pequeñas); en Android se
  pinta sobre la ventana remota y lo abre `[clip]` en la barra de teclas.
  Funciona también en automático (traer o enviar a mano).
- Al enviar desde aquí, «En el destino» se vacía: su portapapeles pasa a ser
  el de este equipo.

## Verificación

- Tests: `RemoteClipboardTest` (manual: nada al enfocar, solo lo enviado se
  puede pegar, lo del destino se ve y se trae por trozos; agente sin manual no
  comparte; automático guarda para el panel el texto llegado fuera de las
  ventanas), `ConfigMigrationTest` (booleano → modo, idempotente; escritorio
  manual por defecto) y todo `:shared:desktopTest` en verde; Android compila.
  Tests de Go de `agent/internal/clip` y `apps` en verde.
- Escritorio, de verdad: destino en un KWin anidado con una app GTK4 de prueba
  servida por `titan-appsprobe`, cliente (arnés temporal con
  `RemoteAppWindows`) en otro KWin anidado manejado con `titan-winprobe` (al
  que se añadió el paso `chord:`). Comprobado: el atajo abre el panel sin que
  llegue la tecla a la app; en manual el texto copiado en el destino sale como
  «Texto · 27 B» y no llega hasta «Traer a este PC»; la miniatura de una imagen
  local; Ctrl+Alt+Mayús+V pega una imagen del cliente en la app del destino;
  con la imagen del cliente sin enviar, Ctrl+V normal pega lo del destino; en
  automático lo copiado en el destino llega solo.
- Android (emulador, build canary de debug, destino el mismo KWin detrás de un
  sshd desechable): una sesión guardada con el formato viejo
  (`"clipboard": true`) aparece en «automático»; se cambió a manual en el
  editor; `[clip]` abre el panel; una imagen copiada en el destino se trajo al
  móvil y «Enviar y pegar» la pegó en la app del destino.
- Capturas fuera del repositorio (carpeta local del usuario
  `titan-clip-panel`).

## Resultado

Tres modos por sesión y panel del portapapeles en las aplicaciones remotas,
en escritorio y Android. El visor del escritorio remoto lo engancha
«portapapeles: escritorio remoto» con las mismas piezas (`ClipboardPanel`,
`ClipboardKeys`, `sendAndPaste`).

Sin probar: el cliente de escritorio en Windows (no hubo turno para la VM), un
KDE Plasma real como destino con apps de verdad (Claude Code), el atajo con un
teclado físico en Android y el aviso con un agente anterior fuera de los
tests.

## Cómo probarlo

- **Dónde:** canary desde el commit de `main` que lleve esta rama (o build de
  debug de la rama `clip-panel`), con el agente canary de ese mismo commit en
  el destino (se actualiza solo al conectar). Destino KDE Plasma en Wayland.
- **Preparación:** una sesión de aplicaciones remotas con una app que copie y
  pegue texto e imágenes (p. ej. Claude Code en Konsole, o un editor).

1. Abre la sesión en el editor: «Compartir el portapapeles» tiene
   automático / manual / desactivado y una sesión que ya compartía sale en
   automático. Ponla en **manual**, guarda y abre la sesión.
2. Copia un texto en la app remota. En su ventana pulsa **Ctrl+Alt+Mayús+C**
   (en Android, `[clip]`): «En el destino» dice «Texto · N B» y tu
   portapapeles no ha cambiado. Pulsa «Traer a este PC»: ya puedes pegarlo
   aquí.
3. Copia una captura en este PC. Vuelve a la app remota y pulsa Ctrl+V: pega
   lo del destino, no la captura. Ahora pulsa **Ctrl+Alt+Mayús+V**: la captura
   se pega en la app remota. El panel la enseña en miniatura en «En este PC».
4. Pon la sesión en automático: todo como antes (Ctrl+V en la ventana remota
   pega lo de aquí) y el panel sigue disponible.
5. En desactivado no cruza nada y el panel no se abre.

**Qué debe pasar:** nada del destino llega a este equipo ni al revés sin
pulsar «Traer», «Pegar en el host» o los atajos, en manual. **Si falla:**
captura del panel, el modo de la sesión, la versión de la app y del agente
(panel del agente) y el sistema del cliente.
