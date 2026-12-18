---
Nombre: 'Soltar en la terminal SSH y el explorador SFTP'
Estado: 'Pendiente'
Estado desde: 2026-12-18
Resumen: 'Soltar archivos o imágenes sobre una terminal SSH los sube por SFTP y escribe sus rutas como un pegado (reutiliza pasteFiles de la fase 4 de ADR-0038); soltar texto lo pega. Sobre el explorador SFTP los sube a la carpeta abierta o a la carpeta bajo el punto. En escritorio y en Android.'
Decisiones: '[[ADR-0039 Arrastrar y soltar entre el cliente y el destino]]'
Bloqueada: []
Prueba: ''
Esperando a: ''
Versión: ''
Fecha de creación: 2026-12-18T13:00:00+01:00
Última modificación: 2026-12-18T13:00:00+01:00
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
- SFTP: subida a la carpeta abierta o a la carpeta bajo el punto, con la
  bandeja de transferencias.
- Escritorio y Android (pantalla partida), probados contra el sshd de pruebas.

## Verificación

<Se rellena al completar.>

## Resultado

<Se rellena al completar.>
