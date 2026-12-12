// Copyright TrueNAS 2026
// SPDX-License-Identifier: MPL-2.0

package filesystem_directory

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/truenas/terraform-provider-truenas/internal/normalize"
)

// FilesystemDirectoryModel is the Terraform state/plan model for a
// truenas_filesystem_directory resource.
type FilesystemDirectoryModel struct {
	ID   types.String        `tfsdk:"id"`
	Path types.String        `tfsdk:"path"`
	Mode normalize.OctalMode `tfsdk:"mode"`
}

// fsStatAPI is the part of filesystem.stat's answer this resource reads.
// mode is the full st_mode, file-type bits included.
type fsStatAPI struct {
	Mode int64  `json:"mode"`
	Type string `json:"type"`
}

// defaultMode is filesystem.mkdir's own default (FilesystemMkdirOptions).
const defaultMode = "755"

func isSet(v normalize.OctalMode) bool { return !v.IsNull() && !v.IsUnknown() }

// modeBits returns the permission bits of a configured mode.
func modeBits(v normalize.OctalMode) (uint32, error) {
	m, err := normalize.ParseOctalMode(v.ValueString())
	if err != nil {
		return 0, fmt.Errorf("mode %q: %w", v.ValueString(), err)
	}
	return m, nil
}

// modeFromStat keeps the configured spelling of mode ("755" or "0755") when
// it means the same bits as the directory has, so a 3-digit mode doesn't
// plan a change after every read.
func modeFromStat(current normalize.OctalMode, stMode int64) normalize.OctalMode {
	bits := stMode & 0o7777
	if isSet(current) {
		if m, err := modeBits(current); err == nil && int64(m) == bits {
			return current
		}
	}
	return normalize.NewOctalModeValue(fmt.Sprintf("%04o", bits))
}

// mkdirParams builds filesystem.mkdir's argument. A configured mode must
// take (raise_chmod_error, so the directory is removed again when it
// can't); with none, the default is asked for but a failed chmod is
// ignored, so a directory under a RESTRICTED NFSv4 ACL keeps the ACL it
// inherited.
func mkdirParams(p string, mode normalize.OctalMode) (map[string]any, error) {
	m := defaultMode
	raise := false
	if isSet(mode) {
		bits, err := modeBits(mode)
		if err != nil {
			return nil, err
		}
		m = fmt.Sprintf("%o", bits)
		raise = true
	}
	return map[string]any{
		"path":    p,
		"options": map[string]any{"mode": m, "raise_chmod_error": raise},
	}, nil
}
