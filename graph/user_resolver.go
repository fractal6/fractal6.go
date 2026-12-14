/*
 * Fractale - Self-organisation for humans.
 * Copyright (C) 2026 Fractale Co
 *
 * This file is part of Fractale.
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU Affero General Public License as
 * published by the Free Software Foundation, either version 3 of the
 * License, or (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU Affero General Public License for more details.
 *
 * You should have received a copy of the GNU Affero General Public License
 * along with Fractale.  If not, see <http://www.gnu.org/licenses/>.
 */

package graph

import (
	"context"

	"github.com/99designs/gqlgen/graphql"

	"fractale/fractal6.go/graph/model"
	. "fractale/fractal6.go/internal/tools"
	"fractale/fractal6.go/web/auth"
)

// updateUserHook validates the display name; an empty name clears it, as at signup.
func updateUserHook(ctx context.Context, obj any, next graphql.Resolver) (any, error) {
	var input model.UpdateUserInput
	ExtractInput(ctx, &input)
	if input.Set != nil {
		if name := Deref(input.Set.Name); name != "" {
			if err := auth.ValidateName(name); err != nil {
				return nil, err
			}
		}
	}

	return next(ctx)
}
