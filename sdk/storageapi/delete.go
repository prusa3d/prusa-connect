package storageapi

// Deleting files from a storage over the module wire.

import (
	"context"
	"fmt"

	"github.com/prusa3d/prusa-connect/sdk/wirerpc"
)

// MethodDelete removes files from a storage. It removes files only: a path
// that names a folder or a link is refused with ErrInvalidPath, and the call
// then removes nothing. A path that names no file counts as removed, so two
// callers cleaning the same folder do not fail each other.
const MethodDelete wirerpc.Method = "storage.delete"

// MaxDeletePaths is the most paths one delete names. It is the bound of the
// HTTP batch delete, and a caller with more sends several calls.
const MaxDeletePaths = 1000

// DeleteParams is the parameters of MethodDelete.
type DeleteParams struct {
	// Principal is who the call is made for, and empty for the module's own
	// work.
	Principal string `json:"principal,omitempty"`

	Storage string `json:"storage"`
	// Paths are the files to remove, each relative to the storage's root.
	Paths []string `json:"paths"`
}

// Validate checks one delete against the limits of this contract.
func (p DeleteParams) Validate() error {
	switch {
	case len(p.Paths) == 0:
		return fmt.Errorf("%w: the call names no file to delete", ErrNoFile)
	case len(p.Paths) > MaxDeletePaths:
		return fmt.Errorf("%w: the call names %d paths and the limit is %d",
			ErrInvalidPath, len(p.Paths), MaxDeletePaths)
	}

	for _, path := range p.Paths {
		if err := validTarget(p.Principal, "", p.Storage, path); err != nil {
			return err
		}
	}

	return nil
}

// CodeDeletePartial is the wire code of ErrDeletePartial.
const CodeDeletePartial = 5006

// Delete removes files from a storage. It needs the write_storage
// permission, and read_storage to tell a file from a folder. The deletes are
// not one atomic step: an ErrDeletePartial answer means some files stayed and
// the ones removed stay removed. List the folder and send what remains.
func (c *Client) Delete(ctx context.Context, params DeleteParams) error {
	if err := params.Validate(); err != nil {
		return fmt.Errorf("storageapi: %s: %w", MethodDelete, err)
	}

	var answered struct{}

	return c.call(ctx, MethodDelete, params, &answered)
}
