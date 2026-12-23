// SPDX-FileCopyrightText: 2025 The Kepler Authors
// SPDX-License-Identifier: Apache-2.0

package reconciler

import (
	"context"
	"fmt"

	"github.com/go-logr/logr"
	"github.com/sustainable.computing.io/kepler-operator/pkg/utils/k8s"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	ctrlutil "sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

type Finalizer struct {
	Resource  client.Object
	Finalizer string
	Logger    logr.Logger
}

func (r Finalizer) Reconcile(ctx context.Context, c client.Client, s *runtime.Scheme) Result {
	logger := r.Logger.WithValues("reconciler", "finalizer")

	// NOTE: we can safely typecast since Resource is a client.Object

	// refresh the object before adding or removing Finalizer
	refreshed := r.Resource.DeepCopyObject().(client.Object)
	objKey := client.ObjectKeyFromObject(r.Resource)
	if err := c.Get(ctx, objKey, refreshed); err != nil {
		if errors.IsNotFound(err) {
			logger.V(3).Info("object is already deleted; no action taken", "key", objKey)
			return Result{}
		}
		return Result{Action: Requeue, Error: r.error("failed to refresh", err)}
	}

	deleted := !refreshed.GetDeletionTimestamp().IsZero()
	hasFinalizer := ctrlutil.ContainsFinalizer(refreshed, r.Finalizer)

	logger.V(3).Info("finalizer state", "deleted", deleted, "finalizer", hasFinalizer)

	// NOTE: send only the finalizer. An update writes back the whole object, and the operator
	// would then own fields that the user has set
	patch := client.MergeFromWithOptions(refreshed.DeepCopyObject().(client.Object), client.MergeFromWithOptimisticLock{})

	if deleted && hasFinalizer {
		logger.V(3).Info("removing finalizer")

		ctrlutil.RemoveFinalizer(refreshed, r.Finalizer)
		err := c.Patch(ctx, refreshed, patch)
		return Result{Error: err, Action: Stop}
	}

	if !deleted && !hasFinalizer {
		logger.V(3).Info("no finalizer found; adding it")

		ctrlutil.AddFinalizer(refreshed, r.Finalizer)
		err := c.Patch(ctx, refreshed, patch)
		return Result{Error: err, Action: Stop}
	}

	return Result{}
}

func (r Finalizer) error(msg string, err error) error {
	return fmt.Errorf("%s: finalizer: %s : %w", k8s.GVKName(r.Resource), msg, err)
}
