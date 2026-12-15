---
Nombre: 'Aplicaciones remotas en Android'
Estado: 'En curso'
Estado desde: 2026-12-15
Resumen: 'Usar desde el móvil las apps del host de una sesión de aplicaciones remotas: cada ventana es una pantalla propia de Android, con su nombre y su icono en recientes, y cada app publicada puede tener un acceso directo en el launcher. La ventana del host toma el tamaño del móvil mientras se usa desde él.'
Decisiones: 'El 2026-12-15 el usuario decide: las ventanas son «apps» de Android desde el principio (entrada propia en recientes y accesos directos), no una vista dentro de la pestaña; la ventana del host se ajusta siempre al tamaño del móvil. Diseño en [[ADR-0035 Aplicaciones remotas en Android como actividades]].'
Bloqueada: []
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-15T23:50:00+01:00
Última modificación: 2026-12-15T23:50:00+01:00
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

## Verificación

<Se rellena al completar.>

## Resultado

<Se rellena al completar.>
