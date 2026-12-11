---
title: "ADR-20261201-eh3: a module deletes files from a storage"
description: "storage.delete: a module removes up to 1000 files of a storage in one call, through the same storage plane the HTTP batch delete goes through. It takes write_storage and read_storage, and it refuses a folder."
date: 2026-12-01
status: proposed
supersedes: []
amends: []
tags:
  - adr
  - modules
  - storage
---
# ADR-20261201-eh3: a module deletes files from a storage

<!-- nav:related -->
> [!NOTE]
> Index: [decisions](README.md) | Related: [ADR-20261026-c7m](20261026-c7m-a-module-writes-a-file-into-a-storage.md), [ADR-20261123-vvb](20261123-vvb-the-core-deletes-a-file-a-module-hands-it.md)

A module could read a file in a storage and write one, and could not remove
one. A module that keeps a storage tidy, such as one that removes old camera
snapshots, had to call `POST /api/v1/storages/{storage}/deletions` with an API
credential the operator pasted into its settings. The module then held every
right of that credential, and its manifest no longer said what it could do.

`storage.delete` removes files under the permissions the operator approved at
install.

## rules

### the call

1. The method is `storage.delete`. Its params are `principal`, `storage` and
   `paths`. `paths` holds 1 to 1000 paths (`storageapi.MaxDeletePaths`), the
   bound of the HTTP batch delete.
2. A path names a file. A batch where any path names a folder or a link is
   refused with `ErrInvalidPath`, naming that path, before the first delete,
   and the call removes nothing.
3. A path that names no file counts as removed and is not sent to the delete.
   Only a path the storage answered as a file reaches it.
4. The deletes are not one atomic step. When a file stays in place, the answer
   is `ErrDeletePartial`, code 5006, and the files removed stay removed.

### what the host does

5. The host deletes through the storage plane that serves the HTTP batch
   delete. It refuses a path that leaves the storage and a path that names the
   storage root, as that delete does.

### who may delete

6. The call takes `write_storage` on the storage kind, the permission the HTTP
   delete takes.
7. The call also takes `read_storage`, because telling a file from a folder is
   a read. A module without it would learn which of its paths are folders.
8. A call naming a person runs as that person while the host is serving their
   request, as `storage.write` does (ADR-20261026-c7m rule 11).
9. A call naming nobody is held to the instance's `permissions:` list first,
   and then to the graph for the instance's own principal
   (ADR-20261026-c7m rule 12).
10. A module names `capability: storage.delete` in `requires`.

## enforcement

| rule | gate |
|---|---|
| 1, 4 | `TestADeleteCrossesTheWireAndIsHeldToTheBounds` in `sdk/storageapi` |
| 2, 3 | `TestADeleteRemovesFilesOnly` in `internal/app` |
| 5 | `TestAModuleCannotDeleteOutsideTheStorage` in `internal/app` |
| 6, 7, 9 | `TestAModuleDeletesOnlyWhatItWasGranted` in `internal/app`, in both directions |
| 8 | `TestADeleteInAPersonsNameNeedsTheirOpenRequest` in `internal/app/resourcehost` |
| 10 | `Capabilities` in `internal/app/resourcehost/requires.go` lists the method |

## rejected

| option | why not |
|---|---|
| remove a folder with everything under it, as the HTTP delete does | one wrong path removes a tree, and the modules that asked for this remove files |
| remove a folder only when it is empty | no module that asked for this needs it. It can be added without changing rules 1 to 10 |
| answer each path's result | `DeleteMany` answers one error for the batch. A module that cleans a folder lists it again on its next run |
| a new permission for deleting | the module removes what is in a storage, which `write_storage` already allows over HTTP |

## open items

- the host looks at a path and then deletes it. A folder made at that path
  between the two steps is removed with what it holds. A provider delete that
  refuses a folder closes the gap
- `write_storage` is granted on the storage kind, so a module that may delete
  may delete in every storage
