# TODO

## Workspace Import: replace completo en lugar de create-only

Estado actual:
- El import de workspace siempre crea uno nuevo.
- El nombre no sirve como identidad porque `db_workspace` no tiene unicidad por `name`.
- Para soportar `paste -> update si existe, create si no`, hace falta identidad estable en el JSON exportado.

### Objetivo

Cambiar el flujo de import/export de workspaces para que:
- exporte un identificador estable del workspace fuente
- al importar:
  - si ese identificador ya existe localmente, haga replace completo del workspace existente
  - si no existe, cree un workspace nuevo

### Diseño recomendado

1. Agregar identidad estable al formato portable
- Incorporar un campo tipo `workspaceRef` o `sourceWorkspaceId` en el JSON exportado.
- No usar `oid` local de DB como id de runtime/import.
- Guardar ese identificador también en `workspace.meta`, por ejemplo:
  - `workspace:portableid`

2. Resolver import por identidad, no por nombre
- Durante import:
  - leer `workspaceRef` del JSON
  - buscar un workspace existente con `meta["workspace:portableid"] == workspaceRef`
  - si existe, hacer replace completo sobre ese workspace
  - si no existe, crear uno nuevo y persistir ese `workspaceRef`

3. Implementar replace completo del workspace existente
- Reemplazar tabs/layout/blocks del workspace destino, no hacer merge.
- Mantener el `workspaceId` local si se está actualizando uno existente.
- Aplicar:
  - `name` desde el input del usuario
  - `icon`, `color`, `meta` desde el JSON importado
- El replace debe:
  - borrar tabs existentes del workspace destino
  - borrar sus blocks/subblocks/layoutstate asociados
  - recrear tabs y contenido desde el portable JSON
  - restaurar `activeTabId`

4. Cuidar consistencia si el workspace está abierto
- Si el workspace que se va a reemplazar está abierto en alguna ventana:
  - definir si se permite igual o si se fuerza refresh/reload
  - opción recomendada: permitirlo y emitir updates/eventos completos al final
- Verificar que no queden block controllers viejos corriendo para tabs/blocks eliminados.

5. Hacer el replace transaccional
- El replace debe ejecutarse dentro de una sola transacción.
- Si algo falla:
  - rollback total
  - no dejar tabs, blocks ni layoutstates huérfanos

6. UX en Settings
- Cambiar el botón/import action para que indique algo como:
  - `Create or Update Workspace from JSON`
- Si el JSON corresponde a un workspace ya conocido:
  - mostrar mensaje previo o estado visible:
    - `This import will update an existing workspace`
- Si no existe:
  - mantener comportamiento de creación

7. Compatibilidad del formato
- `schemaVersion` se mantiene.
- Si falta `workspaceRef` en JSON viejo:
  - fallback a create-only
  - no intentar update por nombre

### Pruebas

- Exportar un workspace, importarlo dos veces, confirmar que la segunda vez actualiza el mismo workspace y no crea duplicado.
- Cambiar manualmente el JSON entre imports y verificar que el workspace existente se reemplaza por completo.
- Confirmar que tabs borrados en el JSON desaparecen del workspace actualizado.
- Confirmar que blocks/subblocks removidos no quedan huérfanos.
- Confirmar que el `activeTabId` queda consistente después del replace.
- Confirmar que un JSON sin `workspaceRef` sigue creando un workspace nuevo.
- Confirmar que dos workspaces pueden seguir teniendo el mismo nombre sin afectar la resolución de update.

### Notas

- No usar nombre como clave de update.
- No tocar `widgets.json`, `settings.json` ni otras configs globales en este replace.
- Si más adelante se quiere soporte de archivo `.json`, debería reutilizar exactamente el mismo formato portable.
