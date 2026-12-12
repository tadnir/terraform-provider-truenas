// Copyright TrueNAS 2026
// SPDX-License-Identifier: MPL-2.0

package filesystem_directory_test

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/truenas/terraform-provider-truenas/internal/acctest"
)

// TestAccFilesystemDirectory_basic makes a directory in a dataset fixture
// with a mode and checks it server-side, changes the mode, imports it by
// path, then removes only the directory resource and checks the documented
// Delete semantic: the directory stays, and a new resource adopts it as is.
func TestAccFilesystemDirectory_basic(t *testing.T) {
	datasetName := fmt.Sprintf("%s/%s", acctest.TestPool(), acctest.RandName("tf-acc-fsdir-ds"))
	path := "/mnt/" + datasetName + "/example"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: acctest.ProviderConfig() + testAccFilesystemDirectoryConfig(datasetName, "test", path, `mode = "0750"`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("truenas_filesystem_directory.test", "id", path),
					resource.TestCheckResourceAttr("truenas_filesystem_directory.test", "mode", "0750"),
					testAccCheckDirectoryStat(path, "0750"),
				),
			},
			{
				Config: acctest.ProviderConfig() + testAccFilesystemDirectoryConfig(datasetName, "test", path, `mode = "0700"`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("truenas_filesystem_directory.test", "mode", "0700"),
					testAccCheckDirectoryStat(path, "0700"),
				),
			},
			{
				ResourceName:      "truenas_filesystem_directory.test",
				ImportState:       true,
				ImportStateId:     path,
				ImportStateVerify: true,
			},
			{
				Config: acctest.ProviderConfig() + testAccFilesystemDirectoryConfig(datasetName, "", "", ""),
				Check:  testAccCheckDirectoryStat(path, "0700"),
			},
			{
				// Without a mode, the directory that is already there is
				// adopted and keeps its mode.
				Config: acctest.ProviderConfig() + testAccFilesystemDirectoryConfig(datasetName, "adopted", path, ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("truenas_filesystem_directory.adopted", "mode", "0700"),
					testAccCheckDirectoryStat(path, "0700"),
				),
			},
		},
	})
}

// TestAccFilesystemDirectory_missingParent checks that a directory whose
// parent doesn't exist fails instead of making the parents.
func TestAccFilesystemDirectory_missingParent(t *testing.T) {
	datasetName := fmt.Sprintf("%s/%s", acctest.TestPool(), acctest.RandName("tf-acc-fsdir-ds"))
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      acctest.ProviderConfig() + testAccFilesystemDirectoryConfig(datasetName, "test", "/mnt/"+datasetName+"/missing/example", ""),
				ExpectError: regexp.MustCompile(`filesystem.mkdir`),
			},
		},
	})
}

// testAccFilesystemDirectoryConfig is the dataset fixture, plus a directory
// resource named name at path with the given mode line unless name is "".
func testAccFilesystemDirectoryConfig(datasetName, name, path, modeLine string) string {
	cfg := fmt.Sprintf(`
resource "truenas_dataset" "fixture" {
  name = %q
}
`, datasetName)
	if name == "" {
		return cfg
	}
	return cfg + fmt.Sprintf(`
resource "truenas_filesystem_directory" %q {
  path = %q
  %s

  depends_on = [truenas_dataset.fixture]
}
`, name, path, modeLine)
}

// testAccCheckDirectoryStat calls filesystem.stat directly and checks that
// path is a directory with the given permission bits.
func testAccCheckDirectoryStat(path, wantMode string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		raw, err := acctest.Client().Call(context.Background(), "filesystem.stat", path)
		if err != nil {
			return fmt.Errorf("filesystem.stat(%s): %v", path, err)
		}
		var st struct {
			Mode int64  `json:"mode"`
			Type string `json:"type"`
		}
		if err := json.Unmarshal(raw, &st); err != nil {
			return fmt.Errorf("parse filesystem.stat response: %v", err)
		}
		if st.Type != "DIRECTORY" {
			return fmt.Errorf("filesystem.stat(%s) type = %s, want DIRECTORY", path, st.Type)
		}
		if got := fmt.Sprintf("%04o", st.Mode&0o7777); got != wantMode {
			return fmt.Errorf("filesystem.stat(%s) mode = %s, want %s", path, got, wantMode)
		}
		return nil
	}
}
