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
	"reflect"
	"testing"
)

func TestScopeFlags_ApplyDropsSharedFromOwned(t *testing.T) {
	f := &scopeFlags{
		owned:    []string{"app/src/server/x.ts", "app/docs/API.md", "app/src/lib/**"},
		ownedSet: true,
		shared:   []string{"app/docs/API.md", "app/src/lib/contract-routes.ts"},
	}
	got, err := f.apply(nil)
	if err != nil {
		t.Fatal(err)
	}
	// A broader pattern that only contains a shared file stays; the check leaves the file out of it.
	if want := []string{"app/src/server/x.ts", "app/src/lib/**"}; !reflect.DeepEqual(got.PathsOwned, want) {
		t.Fatalf("PathsOwned = %v, want %v", got.PathsOwned, want)
	}
}
