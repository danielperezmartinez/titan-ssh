---
Nombre: 'Diálogos, carpetas y enlaces que abre una aplicación remota'
Estado: 'Pendiente'
Estado desde: 2026-12-21
Resumen: 'Cuando una app remota abre algo que es de otro programa del destino (el selector de ficheros del sistema, una carpeta en el gestor de archivos, un enlace en el navegador), el cliente no lo ve: solo enseña ventanas de apps publicadas, y en el móvil esas otras se apartan de la pantalla invisible y salen en el monitor del destino. Decidir qué se hace con cada caso, y ofrecer una vía para mandar fotos y ficheros del móvil a una carpeta del destino.'
Decisiones: ''
Bloqueada: []
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-21T15:00:00+01:00
Última modificación: 2026-12-21T15:00:00+01:00
---

# Diálogos, carpetas y enlaces que abre una aplicación remota

Parte de [[titan-agent desde el móvil con las aplicaciones remotas]]. Responde a
los supuestos F10 y F11 de «titan-agent: ADR-0026 Frontera con titan-ssh en el
uso desde el móvil».

## Objetivo

Que lo que una app remota abre fuera de sí misma se pueda usar desde el cliente,
sobre todo desde el móvil. En titan-agent: el selector de ficheros de `[imagen]`
e «importar», «abrir carpeta» y los enlaces (notas de la versión).

## Punto de partida

- El agente solo sirve las ventanas de las apps publicadas
  (`server.matches` en `agent/internal/apps`) y sus diálogos propios. Una ventana
  de otra app que aparece mientras la publicada está en la pantalla invisible del
  móvil se aparta de ella, para que no se abra donde nadie la ve: sale en el
  monitor del destino.
- GPUI abre el selector de ficheros por el portal (`xdg-desktop-portal`), y en KDE
  el diálogo es una ventana del proceso del portal, no de titan-agent, aunque
  vaya encima de su ventana. «Abrir carpeta» y los enlaces abren el gestor de
  archivos y el navegador del destino.
- Por comprobar: si KWin da como padre (`parent`) de la ventana del portal la de
  la app que lo pidió; si es así, el agente podría servirla como un diálogo más.

## Por decidir

- **Diálogos del sistema (F10):** servir como diálogo de la app la ventana del
  portal cuyo padre sea una ventana publicada, o la del portal sin más.
- **Fotos y ficheros del móvil (F10):** otra vía, sin diálogo del destino: elegir
  en el móvil una foto o un fichero y dejarlo en una carpeta del destino (por
  SFTP sobre la misma conexión, ver [[Sesión SFTP para navegar y descargar archivos]]
  y [[Operaciones de escritura en la sesión SFTP]]); o compartir desde la galería
  de Android hacia titan-ssh. Con el portapapeles de imágenes
  ([[Imágenes en el portapapeles de las aplicaciones remotas]]) ya se puede pegar
  una foto copiada, y con [[Soltar en las aplicaciones remotas y el escritorio remoto]]
  (Por probar) soltarla sobre la ventana desde otra app de Android en pantalla
  partida; falta una vía que no necesite otra app al lado.
- **Carpetas (F10):** abrir el gestor de archivos del destino como otra app
  remota temporal, o el explorador SFTP de titan-ssh en esa ruta.
- **Enlaces (F11):** abrirlos en el móvil o en el destino. Haría falta que el
  agente se entere de la URL (p. ej. un manejador propio de `x-scheme-handler/https`
  solo mientras se usa desde el móvil, o la llamada `OpenURI` del portal) sin
  cambiar de forma permanente el navegador del usuario. Relacionado:
  [[Abrir programas en el escritorio del usuario desde el destino]].

## Criterios de finalización

- Decisión del usuario para cada caso, en `Decisiones` (y en una ADR si cambia el
  protocolo).
- Desde el móvil, en titan-agent: adjuntar una imagen (por el diálogo o por la
  otra vía), abrir una carpeta y abrir un enlace, sin tener que mirar el monitor
  del destino.
- Probado en el emulador y por el usuario.

## Verificación

<Se rellena al completar.>

## Resultado

<Se rellena al completar.>
