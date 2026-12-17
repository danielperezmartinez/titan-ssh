---
Nombre: 'Pegar imágenes en la terminal y en el explorador SFTP'
Estado: 'Pendiente'
Estado desde: 2026-12-17
Resumen: 'Pegar una imagen en la terminal SSH subiéndola por SFTP y escribiendo su ruta, y copiar y pegar imágenes en el explorador SFTP.'
Decisiones: '[[ADR-0038 Portapapeles con imágenes y modo por sesión]]'
Bloqueada: 
  - "[[Imágenes en el portapapeles de las aplicaciones remotas]]"
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-17T17:35:00+01:00
Última modificación: 2026-12-17T17:35:00+01:00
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

## Verificación

<Se rellena al completar.>

## Resultado

<Se rellena al completar.>
