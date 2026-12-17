---
Nombre: 'Portapapeles compartido en el escritorio remoto'
Estado: 'Pendiente'
Estado desde: 2026-12-17
Resumen: 'Llevar el portapapeles de texto e imágenes, con su panel, al escritorio remoto, en manual de serie.'
Decisiones: '[[ADR-0038 Portapapeles con imágenes y modo por sesión]]'
Bloqueada: 
  - "[[Panel y modo manual del portapapeles compartido]]"
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-17T17:35:00+01:00
Última modificación: 2026-12-17T17:35:00+01:00
---

# Portapapeles compartido en el escritorio remoto

## Objetivo

Que el escritorio remoto comparta texto e imágenes con el mismo panel y los
mismos modos. Hoy «Pegar» teclea el texto y no se puede copiar del destino.


## Criterios de finalización

- KDE y wlroots (`data-control`), X11 (selección `CLIPBOARD`) y Windows (API nativa en el ayudante de escritorio).
- GNOME, por el portal de portapapeles si la versión lo ofrece.
- Donde no se pueda, «Pegar» sigue tecleando el texto.

## Verificación

<Se rellena al completar.>

## Resultado

<Se rellena al completar.>
