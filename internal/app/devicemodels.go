package app

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/prusa3d/prusa-connect/internal/app/config/install"
	"github.com/prusa3d/prusa-connect/internal/app/resource"
	"github.com/prusa3d/prusa-connect/internal/kernel/ref"
	"github.com/prusa3d/prusa-connect/internal/printer/profile"
	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/prusa3d/prusa-connect/sdk/extension"
)

// loadModels reads the recorded dialects after the first reconcile. A
// module need not be running for a page to draw a printer it reached.
func (d *devices) loadModels(ctx context.Context, logger *slog.Logger, store *resource.Store) error {
	types, err := connectorapi.NewRegistry()
	if err != nil {
		return fmt.Errorf("build the connector type registry: %w", err)
	}

	var docs []profile.ModelDoc

	seen := make(map[string]bool)
	for _, declared := range store.Document().Instances {
		spec := declared.Spec
		if declared.Ref.Kind() != ref.KindDriver || !spec.Enabled || store.Held(declared) || seen[spec.Type] {
			continue
		}

		if spec.Runtime != install.RuntimeService || spec.Module == nil || spec.Module.Driver == nil {
			continue
		}

		// The public row names the type, never the operator's instance.
		_, name, _ := strings.Cut(spec.Type, extension.QualifiedSeparator)
		if _, ok := declared.ModuleNamespace(); !ok || extension.ValidateName(name) != nil {
			continue
		}

		recorded := spec.Module.Driver
		block, unread := driverOf(recorded.Dialect, recorded.Baseline)
		if unread != nil {
			logger.WarnContext(ctx, "a driver module's recorded driver block is invalid, so it declares no models",
				"resource", declared.Ref.String(), "error", unread)

			continue
		}

		seen[spec.Type] = true
		docs = appendModels(docs, name, spec.Type, block.dialect.Models)
	}

	models, err := placeModels(ctx, logger, docs, types.Types()...)
	if err != nil {
		return err
	}

	// A module can already list printers from its start goroutine.
	d.mu.Lock()
	d.models = models
	d.mu.Unlock()

	return nil
}

func appendModels(
	docs []profile.ModelDoc, name, qualified string, models []connectorapi.DeviceModel,
) []profile.ModelDoc {
	for _, model := range models {
		docs = append(docs, profile.ModelDoc{
			Model:       model.Model,
			DisplayName: model.DisplayName,
			Vendor:      model.Vendor,
			Icon:        profile.IconGeneric,
			Connector:   name,
			DeclaredBy:  qualified,
			ToolChanger: model.ToolChanger,
			Artwork:     model.Artwork,
		})
	}

	return docs
}

// placeModels checks both sources together so a collision refuses the same
// rows however the drivers were installed.
func placeModels(
	ctx context.Context, logger *slog.Logger, docs []profile.ModelDoc, registrations ...connectorapi.Registration,
) (profile.Catalogue, error) {
	for _, registration := range registrations {
		docs = appendModels(docs, registration.Name().String(), registration.Qualified().String(),
			registration.Dialect().Models)
	}

	catalogue, err := profile.Place(docs...)
	if err != nil {
		return profile.Catalogue{}, fmt.Errorf("place the device models the drivers declared: %w", err)
	}

	for _, refusal := range catalogue.Refused() {
		logger.ErrorContext(ctx, "a declared device model was refused",
			"model", refusal.Model,
			"type", refusal.DeclaredBy,
			"collides_with", refusal.CollidesWith(),
			"remedy", refusal.Remedy())
	}

	return catalogue, nil
}
