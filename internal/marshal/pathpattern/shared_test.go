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

package pathpattern

import (
	"reflect"
	"testing"
)

func TestWithoutShared(t *testing.T) {
	shared := []string{"app/docs/API.md", "app/src/lib/contract-routes.ts"}
	files := []string{"app/src/server/x.ts", "app/docs/API.md", "app/src/lib/contract-routes.ts", "app/docs/API.md.bak"}
	kept, skipped := WithoutShared(files, shared)
	if want := []string{"app/src/server/x.ts", "app/docs/API.md.bak"}; !reflect.DeepEqual(kept, want) {
		t.Fatalf("kept = %v, want %v", kept, want)
	}
	if want := []string{"app/docs/API.md", "app/src/lib/contract-routes.ts"}; !reflect.DeepEqual(skipped, want) {
		t.Fatalf("skipped = %v, want %v", skipped, want)
	}
	if kept, skipped := WithoutShared(files, nil); !reflect.DeepEqual(kept, files) || skipped != nil {
		t.Fatalf("no shared list must keep every file, got %v / %v", kept, skipped)
	}
}
