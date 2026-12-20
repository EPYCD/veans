// Vikunja is a to-do list application to facilitate your life.
// Copyright 2018-present Vikunja and contributors. All rights reserved.
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package commands

import (
	"context"
	"encoding/json"

	"github.com/spf13/cobra"

	"code.vikunja.io/veans/internal/client"
	"code.vikunja.io/veans/internal/marshal/pathpattern"
	"code.vikunja.io/veans/internal/output"
)

// scopeFlags is shared by `scope` and `create`: both write the same four
// fields, and both need to know which flags were actually passed so an
// omitted list leaves the stored one alone.
type scopeFlags struct {
	owned      []string
	affected   []string
	endpoints  []string
	notes      string
	ownedSet   bool
	affectSet  bool
	endpSet    bool
	notesSet   bool
	clearScope bool
	// repo is .veans.yml's repository, applied to bare paths on write.
	repo string
	// shared is .veans.yml's shared list: generated files no task leases, so
	// a write drops them from paths_owned.
	shared []string
}

func (f *scopeFlags) bind(cmd *cobra.Command) {
	cmd.Flags().StringSliceVar(&f.owned, "paths-owned", nil, "repository-relative globs the task will EDIT (repeatable; leased on claim, e.g. pkg/models/**)")
	cmd.Flags().StringSliceVar(&f.affected, "paths-affected", nil, "globs the task reads or depends on but does not edit (repeatable; advisory)")
	cmd.Flags().StringSliceVar(&f.endpoints, "endpoint", nil, "API surface the task adds or changes, e.g. 'POST /api/v2/tasks/{id}/claim' (repeatable; advisory)")
	cmd.Flags().StringVar(&f.notes, "scope-notes", "", "free-form scope notes, typically what is out of scope (HTML)")
}

func (f *scopeFlags) read(cmd *cobra.Command) {
	f.ownedSet = cmd.Flags().Changed("paths-owned")
	f.affectSet = cmd.Flags().Changed("paths-affected")
	f.endpSet = cmd.Flags().Changed("endpoint")
	f.notesSet = cmd.Flags().Changed("scope-notes")
}

func (f *scopeFlags) any() bool {
	return f.ownedSet || f.affectSet || f.endpSet || f.notesSet
}

// apply folds the passed flags into base and returns the scope to PUT. Every
// path the caller passed goes through pathpattern.Canonical first: it applies
// the configured repository namespace to bare paths and canonicalises the
// spelling, so what is stored is what a lease, an overlap check and a
// chokepoint queue will all compare later. A path that cannot be canonicalised
// is an error here rather than a claim on a file nobody meant to claim.
func (f *scopeFlags) apply(base *client.TaskScope) (*client.TaskScope, error) {
	out := &client.TaskScope{
		PathsOwned:    []string{},
		PathsAffected: []string{},
		Endpoints:     []string{},
	}
	if base != nil {
		if base.PathsOwned != nil {
			out.PathsOwned = base.PathsOwned
		}
		if base.PathsAffected != nil {
			out.PathsAffected = base.PathsAffected
		}
		if base.Endpoints != nil {
			out.Endpoints = base.Endpoints
		}
		out.Notes = base.Notes
	}
	if f.ownedSet {
		owned, err := pathpattern.CanonicalAll(f.owned, f.repo)
		if err != nil {
			return nil, output.Wrap(output.CodeValidation, err, "--paths-owned: %v", err)
		}
		out.PathsOwned = withoutSharedPatterns(owned, f.shared)
	}
	if f.affectSet {
		affected, err := pathpattern.CanonicalAll(f.affected, f.repo)
		if err != nil {
			return nil, output.Wrap(output.CodeValidation, err, "--paths-affected: %v", err)
		}
		out.PathsAffected = affected
	}
	if f.endpSet {
		out.Endpoints = f.endpoints
	}
	if f.notesSet {
		out.Notes = f.notes
	}
	return out, nil
}

func newScopeCmd() *cobra.Command {
	f := &scopeFlags{}
	cmd := &cobra.Command{
		Use:   "scope <id>",
		Short: "Show or set a task's scope: the files it owns, touches and the endpoints it changes",
		Long: `Without flags, prints the task's scope. With flags, replaces the given
fields and prints the result; fields you don't pass are kept.

paths-owned is the only enforced part: claiming the task leases those globs
for the project, and any other task whose paths-owned overlap an active lease
cannot be claimed until the holder is done or released. Everything else is
context for the agent working the task.

Paths are canonical: relative to the REPOSITORY root, forward slashes, no
leading "/", no "./", no ".." and no trailing slash. When the app lives in a
sub-directory the sub-directory is part of the path — an app in
captain-yard-web/ claims "captain-yard-web/src/db/schema.ts", never
"src/db/schema.ts". Globs: * matches within a segment, ** across segments;
a bare directory such as pkg/models covers its whole subtree. In a project
spanning several repositories a "repo:" prefix comes first, and .veans.yml's
repository adds it to bare paths for you.

The repository root is the base because that is what git prints, and a lease
is exclusion enforced by comparing strings: two spellings of one file are two
claims that cannot see each other.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			rt, err := loadRuntime(cmd.Context())
			if err != nil {
				return err
			}
			f.read(cmd)
			f.repo = rt.cfg.Repository
			f.shared = rt.cfg.Shared
			id, err := rt.resolveTaskID(cmd.Context(), args[0])
			if err != nil {
				return err
			}

			if f.clearScope {
				if f.any() {
					return output.New(output.CodeValidation, "--clear cannot be combined with other scope flags")
				}
				if err := rt.client.DeleteTaskScope(cmd.Context(), id); err != nil {
					return err
				}
			}

			var scope *client.TaskScope
			if f.any() {
				scope, err = setScope(cmd.Context(), rt, id, f)
			} else {
				scope, err = rt.client.GetTaskScope(cmd.Context(), id)
			}
			if err != nil {
				return err
			}
			return json.NewEncoder(cmd.OutOrStdout()).Encode(scope)
		},
	}
	f.bind(cmd)
	cmd.Flags().BoolVar(&f.clearScope, "clear", false, "remove the scope and any leases derived from it")
	return cmd
}

// setScope merges the flags over the stored scope and writes it back. A
// CONFLICT means the task already holds leases and the new paths_owned
// collide with another task's — the caller must narrow them or wait.
func setScope(ctx context.Context, rt *runtime, id int64, f *scopeFlags) (*client.TaskScope, error) {
	current, err := rt.client.GetTaskScope(ctx, id)
	if err != nil {
		return nil, err
	}
	scope, err := f.apply(current)
	if err != nil {
		return nil, err
	}
	return rt.client.PutTaskScope(ctx, id, scope)
}

// withoutSharedPatterns drops from owned every pattern a shared pattern covers:
// a lease on a generated file only makes every other task that regenerates it
// wait. A broader pattern that merely contains a shared file is kept; the
// check leaves the shared file out of it.
func withoutSharedPatterns(owned, shared []string) []string {
	if len(shared) == 0 {
		return owned
	}
	out := make([]string, 0, len(owned))
	for _, p := range owned {
		if pathpattern.MatchAny(shared, p) {
			continue
		}
		out = append(out, p)
	}
	return out
}
