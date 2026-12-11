// Copyright TrueNAS 2026
// SPDX-License-Identifier: MPL-2.0

package filesystem_directory

import (
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/truenas/terraform-provider-truenas/internal/normalize"
)

var (
	pathRegexp = regexp.MustCompile(`^/mnt/[^/]+/(?:.*[^/])$`)
	modeRegexp = regexp.MustCompile(`^[0-7]{3,4}$`)
)

func resourceSchema() schema.Schema {
	return schema.Schema{
		Description: "Manages a directory on a TrueNAS pool, made with filesystem.mkdir: a plain folder " +
			"inside a dataset, for when a dataset of its own isn't wanted. The parent directory must exist. " +
			"A directory that is already there is adopted as is. A new directory inherits its parent's " +
			"ACL; set its owner and ACL with truenas_filesystem_acl or truenas_filesystem_permissions. " +
			"TrueNAS has no API to delete a directory, so destroying this resource only removes it from " +
			"state and leaves the directory in place (it goes when its dataset does).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "The directory's path.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"path": schema.StringAttribute{
				Required: true,
				Description: "Absolute path of the directory, under /mnt/<pool>/. Its parent must exist. " +
					"Changing it makes a new directory (the old one is left in place).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.RegexMatches(pathRegexp, "must be a directory path under /mnt/<pool>/, without a trailing slash"),
				},
			},
			"mode": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Description: "UNIX permission bits in octal, e.g. \"0755\" or \"755\", given to the directory " +
					"when it is made and set with filesystem.setperm when changed. When unset, a new directory " +
					"is made with filesystem.mkdir's default 0755 and keeps whatever its parent's ACL gives it " +
					"(on a dataset with an NFSv4 ACL and aclmode RESTRICTED the mode can't be changed, and the " +
					"inherited ACL stays as is); an adopted one keeps its mode. Read back from filesystem.stat.",
				Validators: []validator.String{stringvalidator.RegexMatches(
					modeRegexp, "must be 3 or 4 octal digits, e.g. \"0755\" or \"755\"",
				)},
				CustomType: normalize.OctalModeType{},
				PlanModifiers: []planmodifier.String{
					normalize.KeepStateIfEquivalent(normalize.OctalModeType{}),
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}
