---
Nombre: 'Aplicaciones remotas en Android'
Estado: 'Por probar'
Estado desde: 2026-12-16
Resumen: 'Usar desde el móvil las apps del host de una sesión de aplicaciones remotas: cada ventana es una pantalla propia de Android, con su nombre y su icono en recientes, y cada app publicada puede tener un acceso directo en el launcher. La ventana del host toma el tamaño del móvil mientras se usa desde él.'
Decisiones: 'El 2026-12-15 el usuario decide: las ventanas son «apps» de Android desde el principio (entrada propia en recientes y accesos directos), no una vista dentro de la pestaña; la ventana del host se ajusta siempre al tamaño del móvil. Diseño en [[ADR-0035 Aplicaciones remotas en Android como actividades]].'
Bloqueada: []
Prueba: 'Abrir Obsidian y Konsole de un PC real desde la canary del móvil: gestos, zoom, teclado, recientes y acceso directo'
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-15T23:50:00+01:00
Última modificación: 2026-12-16T00:45:00+01:00
---

# Aplicaciones remotas en Android

Subtarea de [[Aplicaciones remotas del host como apps del cliente]], que dejó
Android fuera en [[ADR-0034 Aplicaciones remotas en modo espejo]] §5.

## Objetivo

Abrir Obsidian o Konsole del host desde el móvil como si fueran apps
instaladas en él. El agente y el protocolo no cambian: es el cliente de
Android del modo `--apps` que ya usa el escritorio.

## Criterios de finalización

- La canary de Android ofrece el tipo de sesión «aplicaciones remotas», con la
  misma pestaña para elegir qué apps se publican.
- Cada ventana se abre en su propia pantalla, con su entrada en recientes
  (título e icono de la app), y se puede pasar de una a otra.
- Acceso directo en el launcher por app publicada: la abre aunque titan-ssh
  esté cerrado.
- La ventana del host toma el tamaño del móvil al abrirla, al girar y al salir
  el teclado.
- Tocar, desplazar, clic derecho, arrastrar, zoom, teclado del móvil y barra de
  teclas funcionan; los menús y los diálogos de la app se ven y se usan.
- Un microcorte congela la ventana y vuelve sola. Cerrar la ventana en el host
  cierra su pantalla.
- Probado en el emulador y por el usuario.

## Cómo probarlo

**Dónde:** la canary de Android, desde el primer commit de `main` que incluya
esta tarea. Destino: `<host-kde>`, un PC con KDE Plasma 6 en Wayland y la sesión
gráfica abierta.

**Preparación:** en el host, Obsidian y Konsole instalados. La ventana que se
abra desde el móvil cambia de tamaño también en la pantalla del host.

**Pasos:**

1. Crear una sesión de tipo «apps» contra `<host-kde>`, abrirla y publicar
   Obsidian y Konsole. Cada app enseña debajo las ventanas que tiene abiertas.
2. Tocar una ventana de Obsidian: se abre a pantalla completa con el tamaño del
   móvil. Desplazar una nota con el dedo, tocar un enlace y abrir un menú.
3. Mantener pulsado sobre el texto (clic derecho), mantener y mover
   (seleccionar) y hacer zoom con dos dedos.
4. Sacar el teclado con `[kbd]` y escribir con acentos. La ventana encoge para
   dejarle sitio.
5. Abrir también Konsole y pasar de una a otra desde recientes. Dejar el móvil
   un par de minutos en una de ellas: no debe desconectarse.
6. Tocar «acceso directo en el inicio», cerrar titan-ssh desde recientes y
   abrir la app desde el icono nuevo.
7. Pasar de Wi-Fi a datos con una ventana abierta: se atenúa y vuelve sola.
8. Cerrar la ventana en el host: su pantalla se cierra en el móvil.

**Qué enviar si falla:** el paso, una captura (con «Permitir capturas» activado),
la versión de la canary y el texto del error de la pestaña si lo hay.

## Verificación

El 2026-12-16, en el emulador `Pixel_9_Pro_XL` con una build de depuración
canary, contra un KWin virtual anidado (Konsole y KCalc) servido por el código
del agente detrás de un sshd desechable:

- Abrir una ventana, abrir la app sin ventanas y abrir otra ventana más; cada
  una con su tarea en recientes.
- La ventana del host toma el tamaño del móvil al abrir, al girar y con el
  teclado abierto. KCalc en horizontal se queda estrecha por su cuenta; Konsole
  llena la pantalla.
- Toque (7+8=15 en KCalc), rueda, clic derecho, arrastrar para seleccionar,
  teclado del móvil, un menú que se sale de la ventana y un diálogo.
- Más de un minuto en una app remota sin que se pausen las pestañas.
- Al matar la conexión SSH, la ventana se atenúa y vuelve sola.
- Acceso directo con la app muerta y con la app viva; recientes con el proceso
  muerto: reconecta y abre la app.
- Cerrar en el host quita la pantalla y su entrada de recientes; `[x]` cierra la
  ventana en el host.
- `:shared:desktopTest` pasa (con `RemoteAppPaneTest`) y R8 procesa la versión
  de publicación sin errores.

Sin probar: el zoom con dos dedos en pantalla (solo su geometría, con tests),
Obsidian, el ratón y el teclado físicos, la APK con R8 en marcha y un host real.

## Resultado

Android ofrece las aplicaciones remotas en la canary: una actividad por ventana
([[RemoteAppScreen]]), accesos directos en el inicio y la misma pestaña
([[AppsView]]) para publicar apps. De paso se corrige un fallo que también
afectaba al escritorio: la pestaña de apps no enseñaba la confirmación de la
clave del servidor y con un host nuevo se quedaba en «Conectando…».

Limitaciones: la ventana del host conserva el tamaño del móvil al dejarla, y al
ampliar la imagen el texto pierde nitidez y se distinguen algunas líneas finas.
